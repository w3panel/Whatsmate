package handlers

import (
	"context"
	"crypto/subtle"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/websocket"
	"github.com/shridarpatil/whatomate/pkg/waqr"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func (a *App) qrClient() *waqr.Client {
	if a.QRClient != nil {
		return a.QRClient
	}
	return waqr.New(a.Log)
}

func (a *App) qrGatewayContext() (context.Context, context.CancelFunc) {
	timeout := 60 * time.Second
	if a.Config != nil && a.Config.Server.WriteTimeout > 5 {
		srvTimeout := time.Duration(a.Config.Server.WriteTimeout-3) * time.Second
		if srvTimeout < timeout {
			timeout = srvTimeout
		}
	}
	return context.WithTimeout(context.Background(), timeout)
}

func (a *App) resolveQRGatewayConfig(account *models.WhatsAppAccount) (waqr.GatewayConfig, error) {
	var cfg waqr.GatewayConfig
	if a.Config != nil {
		cfg.Provider = a.Config.QRGateway.Provider
		cfg.BaseURL = a.Config.QRGateway.BaseURL
		cfg.APIKey = a.Config.QRGateway.APIKey
		cfg.WebhookSecret = a.Config.QRGateway.WebhookSecret
	}

	if account != nil {
		if account.QRProvider != "" {
			cfg.Provider = account.QRProvider
		}
		if account.GatewayURL != "" {
			cfg.BaseURL = account.GatewayURL
			// Custom per-account gateway URLs are admin/user-supplied and go through
			// the SSRF-guarded HTTPClient when available.
			if a.HTTPClient != nil {
				cfg.HTTPClient = a.HTTPClient
			}
		}
		if account.GatewayAPIKey != "" {
			cfg.APIKey = account.GatewayAPIKey
		}
	}

	cfg.Provider = waqr.NormalizeProvider(cfg.Provider)
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return cfg, fmt.Errorf("QR gateway base URL is not configured; provide a gateway_url or configure [qr_gateway] in config.toml")
	}
	return cfg, nil
}

func (a *App) qrWebhookURL(r *fastglue.Request) string {
	if a.Config != nil && strings.TrimSpace(a.Config.QRGateway.WebhookURL) != "" {
		return strings.TrimSpace(a.Config.QRGateway.WebhookURL)
	}
	basePath := ""
	publicURL := ""
	if a.Config != nil {
		basePath = strings.TrimRight(a.Config.Server.BasePath, "/")
		publicURL = strings.TrimRight(a.Config.Server.PublicURL, "/")
	}
	if publicURL == "" && r != nil {
		scheme := string(r.RequestCtx.Request.Header.Peek("X-Forwarded-Proto"))
		if scheme == "" {
			if r.RequestCtx.IsTLS() {
				scheme = "https"
			} else {
				scheme = "http"
			}
		}
		host := string(r.RequestCtx.Host())
		if host != "" {
			publicURL = scheme + "://" + host
		}
	}
	return publicURL + basePath + "/api/qr-webhook"
}

func mapQRStatusToAccountStatus(qrStatus string) string {
	switch qrStatus {
	case waqr.StatusConnected:
		return "active"
	case waqr.StatusScanQR, waqr.StatusStarting:
		return "pending_qr"
	case waqr.StatusDisconnected, waqr.StatusFailed:
		return "disconnected"
	default:
		return "pending_qr"
	}
}

// GetQRGatewayConfig returns public QR gateway availability for the frontend.
func (a *App) GetQRGatewayConfig(r *fastglue.Request) error {
	if _, _, err := a.requireAuth(r, models.ResourceAccounts, models.ActionRead); err != nil {
		return nil
	}

	hasDefault := a.Config != nil && strings.TrimSpace(a.Config.QRGateway.BaseURL) != ""
	enabled := a.Config != nil && (a.Config.QRGateway.Enabled || hasDefault)
	defaultProvider := waqr.ProviderWAHA
	if a.Config != nil && a.Config.QRGateway.Provider != "" {
		defaultProvider = waqr.NormalizeProvider(a.Config.QRGateway.Provider)
	}

	return r.SendEnvelope(map[string]any{
		"enabled":             enabled,
		"default_provider":    defaultProvider,
		"has_default_gateway": hasDefault,
	})
}

// CreateQRAccount creates a QR-connected WhatsApp account and starts a gateway session.
func (a *App) CreateQRAccount(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceAccounts, models.ActionWrite)
	if err != nil {
		return nil
	}

	var req struct {
		Name              string `json:"name"`
		Provider          string `json:"provider"`
		GatewayURL        string `json:"gateway_url"`
		GatewayAPIKey     string `json:"gateway_api_key"`
		IsDefaultIncoming bool   `json:"is_default_incoming"`
		IsDefaultOutgoing bool   `json:"is_default_outgoing"`
		AutoReadReceipt   bool   `json:"auto_read_receipt"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Account name is required", nil, "")
	}

	accountID := uuid.New()
	sessionName := "wm_" + strings.ReplaceAll(accountID.String(), "-", "")[:16]

	provider := req.Provider
	if provider == "" && a.Config != nil {
		provider = a.Config.QRGateway.Provider
	}
	provider = waqr.NormalizeProvider(provider)

	account := models.WhatsAppAccount{
		BaseModel:         models.BaseModel{ID: accountID},
		OrganizationID:    orgID,
		Name:              req.Name,
		PhoneID:           sessionName,
		BusinessID:        "qr",
		AccessToken:       "",
		ConnectionType:    models.ConnectionTypeQR,
		QRProvider:        provider,
		GatewayURL:        strings.TrimSpace(req.GatewayURL),
		GatewaySession:    sessionName,
		GatewayAPIKey:     strings.TrimSpace(req.GatewayAPIKey),
		Status:            "pending_qr",
		IsDefaultIncoming: req.IsDefaultIncoming,
		IsDefaultOutgoing: req.IsDefaultOutgoing,
		AutoReadReceipt:   req.AutoReadReceipt,
		CreatedByID:       &userID,
		UpdatedByID:       &userID,
	}

	gwCfg, err := a.resolveQRGatewayConfig(&account)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	if err := a.encryptAccountSecrets(&account); err != nil {
		a.Log.Error("Failed to encrypt QR account secrets", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create QR account", nil, "")
	}

	if req.IsDefaultIncoming {
		a.DB.Model(&models.WhatsAppAccount{}).
			Where("organization_id = ? AND is_default_incoming = ?", orgID, true).
			Update("is_default_incoming", false)
	}
	if req.IsDefaultOutgoing {
		a.DB.Model(&models.WhatsAppAccount{}).
			Where("organization_id = ? AND is_default_outgoing = ?", orgID, true).
			Update("is_default_outgoing", false)
	}

	if err := a.DB.Create(&account).Error; err != nil {
		a.Log.Error("Failed to create QR account", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Failed to create QR account (name may already be in use)", nil, "")
	}

	gwCtx, cancel := a.qrGatewayContext()
	defer cancel()

	sessionInfo, startErr := a.qrClient().StartSession(gwCtx, gwCfg, sessionName, a.qrWebhookURL(r))
	if startErr != nil {
		// Roll back the account row so the user isn't left with a broken record.
		a.DB.Unscoped().Delete(&account)
		a.Log.Error("Failed to start QR gateway session", "error", startErr, "session", sessionName)
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, fmt.Sprintf("Failed to start QR gateway session: %s", startErr.Error()), nil, "")
	}

	// WAHA Core falls back to the single "default" session name; persist that resolved name
	// so status checks, sends, and webhooks route to the right account.
	if sessionInfo != nil && sessionInfo.Session != "" && sessionInfo.Session != account.GatewaySession {
		var existingCount int64
		q := a.DB.Model(&models.WhatsAppAccount{}).
			Where("connection_type = ? AND gateway_session = ? AND id <> ?", models.ConnectionTypeQR, sessionInfo.Session, account.ID)
		if account.GatewayURL != "" {
			q = q.Where("gateway_url = ?", account.GatewayURL)
		} else {
			q = q.Where("gateway_url = '' OR gateway_url IS NULL")
		}
		q.Count(&existingCount)
		if existingCount > 0 {
			a.DB.Unscoped().Delete(&account)
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Your WAHA Core gateway only supports one session ('default'), which is already linked to another WhatsApp account. Remove or disconnect the existing QR account first, or upgrade to WAHA Plus for multiple sessions.", nil, "")
		}

		oldSession := account.GatewaySession
		account.GatewaySession = sessionInfo.Session
		account.PhoneID = sessionInfo.Session
		_ = a.DB.Model(&account).Updates(map[string]any{
			"gateway_session": sessionInfo.Session,
			"phone_id":        sessionInfo.Session,
		}).Error
		a.InvalidateQRSessionCache(oldSession)
		a.InvalidateQRSessionCache(account.GatewaySession)
	}

	a.syncAccountFromQRSession(&account, sessionInfo)
	a.DB.Preload("CreatedBy").Preload("UpdatedBy").First(&account, "id = ?", account.ID)
	a.logAudit(orgID, userID, "account", account.ID, models.AuditActionCreated, nil, &account)

	return r.SendEnvelope(map[string]any{
		"account": accountToResponse(account),
		"session": sessionInfo,
	})
}

// GetQRCode fetches the live QR code and connection status for a QR account.
func (a *App) GetQRCode(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceAccounts, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "account")
	if err != nil {
		return nil
	}

	account, err := a.resolveWhatsAppAccountByID(r, id, orgID)
	if err != nil {
		return nil
	}
	if !account.IsQR() {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Account is not a QR connection", nil, "")
	}

	gwCfg, err := a.resolveQRGatewayConfig(account)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	sessionInfo, err := a.qrClient().GetQRCode(context.Background(), gwCfg, account.GatewaySession)
	if err != nil {
		a.Log.Error("Failed to fetch QR code", "error", err, "account", account.Name)
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, fmt.Sprintf("Failed to fetch QR code: %s", err.Error()), nil, "")
	}

	prevStatus := account.Status
	a.syncAccountFromQRSession(account, sessionInfo)
	if prevStatus != account.Status {
		a.broadcastQRStatus(account, sessionInfo.Status)
	}

	return r.SendEnvelope(map[string]any{
		"account": accountToResponse(*account),
		"session": sessionInfo,
	})
}

// ReconnectQRSession restarts the gateway session for a QR account.
func (a *App) ReconnectQRSession(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceAccounts, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "account")
	if err != nil {
		return nil
	}

	account, err := a.resolveWhatsAppAccountByID(r, id, orgID)
	if err != nil {
		return nil
	}
	if !account.IsQR() {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Account is not a QR connection", nil, "")
	}

	gwCfg, err := a.resolveQRGatewayConfig(account)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	gwCtx, cancel := a.qrGatewayContext()
	defer cancel()

	sessionInfo, err := a.qrClient().StartSession(gwCtx, gwCfg, account.GatewaySession, a.qrWebhookURL(r))
	if err != nil {
		a.Log.Error("Failed to reconnect QR session", "error", err, "account", account.Name)
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, fmt.Sprintf("Failed to reconnect QR session: %s", err.Error()), nil, "")
	}

	account.UpdatedByID = &userID
	a.syncAccountFromQRSession(account, sessionInfo)
	a.broadcastQRStatus(account, sessionInfo.Status)

	return r.SendEnvelope(map[string]any{
		"account": accountToResponse(*account),
		"session": sessionInfo,
	})
}

// DisconnectQRSession stops the gateway session without unlinking the device.
func (a *App) DisconnectQRSession(r *fastglue.Request) error {
	return a.closeQRSession(r, false)
}

// LogoutQRSession unlinks the device from the gateway session and clears phone metadata.
func (a *App) LogoutQRSession(r *fastglue.Request) error {
	return a.closeQRSession(r, true)
}

func (a *App) closeQRSession(r *fastglue.Request, logout bool) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceAccounts, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "account")
	if err != nil {
		return nil
	}

	account, err := a.resolveWhatsAppAccountByID(r, id, orgID)
	if err != nil {
		return nil
	}
	if !account.IsQR() {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Account is not a QR connection", nil, "")
	}

	gwCfg, err := a.resolveQRGatewayConfig(account)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	oldAccount := *account
	ctx := context.Background()
	if logout {
		err = a.qrClient().LogoutSession(ctx, gwCfg, account.GatewaySession)
	} else {
		err = a.qrClient().DisconnectSession(ctx, gwCfg, account.GatewaySession)
	}
	if err != nil {
		a.Log.Error("Failed to close QR session", "error", err, "logout", logout, "account", account.Name)
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, fmt.Sprintf("Gateway error: %s", err.Error()), nil, "")
	}

	updates := map[string]any{
		"status":        "disconnected",
		"updated_by_id": &userID,
	}
	account.Status = "disconnected"
	wsStatus := waqr.StatusDisconnected
	if logout {
		updates["status"] = "pending_qr"
		updates["phone_number"] = ""
		updates["display_name"] = ""
		account.Status = "pending_qr"
		account.PhoneNumber = ""
		account.DisplayName = ""
		wsStatus = waqr.StatusScanQR
	}

	if err := a.DB.Model(account).Updates(updates).Error; err != nil {
		a.Log.Error("Failed to update QR account status", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update account status", nil, "")
	}

	a.InvalidateWhatsAppAccountCache(account.PhoneID)
	a.InvalidateQRSessionCache(account.GatewaySession)
	a.broadcastQRStatus(account, wsStatus)
	a.logAudit(orgID, userID, "account", account.ID, models.AuditActionUpdated, &oldAccount, account)

	return r.SendEnvelope(map[string]any{
		"account": accountToResponse(*account),
	})
}

func (a *App) syncAccountFromQRSession(account *models.WhatsAppAccount, info *waqr.SessionInfo) {
	if account == nil || info == nil {
		return
	}
	newStatus := mapQRStatusToAccountStatus(info.Status)
	updates := map[string]any{}
	if newStatus != "" && newStatus != account.Status {
		account.Status = newStatus
		updates["status"] = newStatus
	}
	if info.PhoneNumber != "" && info.PhoneNumber != account.PhoneNumber {
		account.PhoneNumber = info.PhoneNumber
		updates["phone_number"] = info.PhoneNumber
	}
	if info.DisplayName != "" && info.DisplayName != account.DisplayName {
		account.DisplayName = info.DisplayName
		updates["display_name"] = info.DisplayName
	}
	if len(updates) > 0 {
		_ = a.DB.Model(account).Updates(updates).Error
		a.InvalidateWhatsAppAccountCache(account.PhoneID)
		a.InvalidateQRSessionCache(account.GatewaySession)
	}
}

func (a *App) broadcastQRStatus(account *models.WhatsAppAccount, gatewayStatus string) {
	if a.WSHub == nil || account == nil {
		return
	}
	a.WSHub.BroadcastToOrg(account.OrganizationID, websocket.WSMessage{
		Type: websocket.TypeQRStatus,
		Payload: map[string]any{
			"account_id":     account.ID.String(),
			"session":        account.GatewaySession,
			"status":         account.Status,
			"gateway_status": gatewayStatus,
			"phone_number":   account.PhoneNumber,
			"display_name":   account.DisplayName,
		},
	})
}

func (a *App) broadcastQRUpdate(account *models.WhatsAppAccount, ev waqr.IncomingEvent) {
	if a.WSHub == nil || account == nil {
		return
	}
	a.WSHub.BroadcastToOrg(account.OrganizationID, websocket.WSMessage{
		Type: websocket.TypeQRUpdate,
		Payload: map[string]any{
			"account_id": account.ID.String(),
			"session":    account.GatewaySession,
			"status":     ev.Status,
			"qr_code":    ev.QRCode,
			"qr_image":   ev.QRImage,
		},
	})
}

// QRWebhookHandler ingests events from an external WhatsApp Web QR gateway.
func (a *App) QRWebhookHandler(r *fastglue.Request) error {
	if !a.verifyQRWebhookSecret(r) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Invalid webhook secret", nil, "")
	}

	events, err := waqr.ParseWebhookPayload(r.RequestCtx.PostBody())
	if err != nil {
		a.Log.Warn("Invalid QR webhook payload", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid payload", nil, "")
	}

	for _, ev := range events {
		if ev.Session == "" {
			continue
		}
		account, err := a.getWhatsAppAccountByQRSessionCached(ev.Session)
		if err != nil {
			a.Log.Debug("QR webhook for unknown session", "session", ev.Session, "kind", ev.Kind)
			continue
		}
		a.processQREvent(account, ev)
	}

	return r.SendEnvelope(map[string]string{"status": "ok"})
}

func (a *App) verifyQRWebhookSecret(r *fastglue.Request) bool {
	if a.Config == nil || a.Config.QRGateway.WebhookSecret == "" {
		return true
	}
	expected := []byte(a.Config.QRGateway.WebhookSecret)
	candidates := []string{
		string(r.RequestCtx.Request.Header.Peek("X-QR-Webhook-Secret")),
		string(r.RequestCtx.Request.Header.Peek("X-Api-Key")),
		strings.TrimPrefix(string(r.RequestCtx.Request.Header.Peek("Authorization")), "Bearer "),
		string(r.RequestCtx.QueryArgs().Peek("secret")),
	}
	for _, c := range candidates {
		if len(c) == len(expected) && subtle.ConstantTimeCompare([]byte(c), expected) == 1 {
			return true
		}
	}
	return false
}

func (a *App) processQREvent(account *models.WhatsAppAccount, ev waqr.IncomingEvent) {
	switch ev.Kind {
	case waqr.EventQRUpdated:
		a.broadcastQRUpdate(account, ev)

	case waqr.EventSessionStatus:
		info := &waqr.SessionInfo{
			Session:     ev.Session,
			Status:      ev.Status,
			PhoneNumber: ev.PhoneNumber,
			DisplayName: ev.DisplayName,
		}
		a.syncAccountFromQRSession(account, info)
		a.broadcastQRStatus(account, ev.Status)

	case waqr.EventMessageAck:
		var errs []WebhookStatusError
		if ev.AckError != "" {
			errs = append(errs, WebhookStatusError{Message: ev.AckError, Title: ev.AckError})
		}
		a.updateMessageStatus(ev.MessageID, ev.AckStatus, errs)

	case waqr.EventReaction:
		from := a.resolveQRContactIdentifier(context.Background(), account, ev.Session, ev.From)
		a.handleIncomingReaction(account, from, ev.ReactionTargetID, ev.ReactionEmoji, ev.ProfileName)

	case waqr.EventMessage:
		a.processQRMessageEvent(account, ev)
	}
}

func (a *App) resolveQRContactIdentifier(ctx context.Context, account *models.WhatsAppAccount, session, identifier string) string {
	if !strings.HasSuffix(identifier, "@lid") {
		return identifier
	}
	gwCfg, err := a.resolveQRGatewayConfig(account)
	if err != nil {
		return identifier
	}
	if phone, err := a.qrClient().ResolvePhoneFromLID(ctx, gwCfg, session, identifier); err == nil && phone != "" {
		return phone
	}
	return identifier
}

func (a *App) processQRMessageEvent(account *models.WhatsAppAccount, ev waqr.IncomingEvent) {
	if ev.MessageID != "" {
		var existing models.Message
		if err := a.DB.Where("whats_app_message_id = ?", ev.MessageID).First(&existing).Error; err == nil {
			a.Log.Debug("Duplicate QR message skipped", "message_id", ev.MessageID)
			return
		}
	}

	ctx := context.Background()
	if ev.FromMe {
		ev.To = a.resolveQRContactIdentifier(ctx, account, ev.Session, ev.To)
	} else {
		ev.From = a.resolveQRContactIdentifier(ctx, account, ev.Session, ev.From)
	}

	msg := a.qrEventToIncomingMessage(ctx, account, ev)

	if ev.FromMe {
		a.processMessageEchoForAccount(account, msg)
		return
	}
	if msg.From == "" {
		return
	}
	a.processIncomingMessageForAccount(account, msg, ev.ProfileName)
}

func (a *App) qrEventToIncomingMessage(ctx context.Context, account *models.WhatsAppAccount, ev waqr.IncomingEvent) IncomingTextMessage {
	msg := IncomingTextMessage{
		From: ev.From,
		To:   ev.To,
		ID:   ev.MessageID,
		Type: ev.MessageType,
	}
	if msg.Type == "" {
		msg.Type = "text"
	}
	if ev.ReplyToID != "" {
		msg.Context = &struct {
			From string `json:"from"`
			ID   string `json:"id"`
		}{ID: ev.ReplyToID}
	}

	switch msg.Type {
	case "text":
		msg.Text = &struct {
			Body string `json:"body"`
		}{Body: ev.Text}

	case "location":
		msg.Location = &struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Name      string  `json:"name,omitempty"`
			Address   string  `json:"address,omitempty"`
		}{
			Latitude:  ev.Latitude,
			Longitude: ev.Longitude,
			Name:      ev.LocName,
			Address:   ev.Address,
		}

	case "image", "video", "audio", "document", "sticker":
		mediaData := ev.MediaData
		mimeType := ev.MediaMimeType
		if len(mediaData) == 0 && ev.MediaURL != "" {
			if gwCfg, err := a.resolveQRGatewayConfig(account); err == nil {
				downloaded, dlMime, dlErr := a.qrClient().DownloadMedia(ctx, gwCfg, ev.MediaURL)
				if dlErr != nil {
					a.Log.Error("Failed to download QR incoming media", "error", dlErr, "url", redactURLForLog(ev.MediaURL))
				} else {
					mediaData = downloaded
					if mimeType == "" {
						mimeType = dlMime
					}
				}
			}
		}
		if mimeType == "" {
			mimeType = defaultMimeForType(msg.Type)
		}
		var localPath string
		if len(mediaData) > 0 {
			saved, saveErr := a.saveMediaLocally(mediaData, mimeType, ev.MediaFilename)
			if saveErr != nil {
				a.Log.Error("Failed to save QR media locally", "error", saveErr)
			} else {
				localPath = saved
			}
		}
		msg.LocalMedia = &MediaInfo{
			MediaURL:      localPath,
			MediaMimeType: mimeType,
			MediaFilename: ev.MediaFilename,
		}
		msg.LocalCaption = ev.Text
	}

	return msg
}

func defaultMimeForType(msgType string) string {
	switch msgType {
	case "image", "sticker":
		return "image/jpeg"
	case "video":
		return "video/mp4"
	case "audio":
		return "audio/ogg"
	default:
		return "application/octet-stream"
	}
}

// sendQROutgoingMessage routes an outgoing message through the configured QR gateway.
func (a *App) sendQROutgoingMessage(ctx context.Context, req OutgoingMessageRequest, replyToMsgID string) (string, error) {
	gwCfg, err := a.resolveQRGatewayConfig(req.Account)
	if err != nil {
		return "", err
	}
	client := a.qrClient()
	session := req.Account.GatewaySession
	to := req.Contact.PhoneNumber

	switch req.Type {
	case models.MessageTypeText:
		return client.SendText(ctx, gwCfg, session, to, req.Content, replyToMsgID)

	case models.MessageTypeImage, models.MessageTypeVideo, models.MessageTypeAudio, models.MessageTypeDocument:
		data := req.MediaData
		if len(data) == 0 && req.MediaURL != "" {
			data, err = a.readLocalMediaBytes(req.MediaURL)
			if err != nil {
				return "", fmt.Errorf("failed to read local media: %w", err)
			}
		}
		if len(data) == 0 {
			return "", fmt.Errorf("media data is required for QR media messages")
		}
		return client.SendMedia(ctx, gwCfg, session, waqr.SendMediaRequest{
			To:        to,
			MediaType: string(req.Type),
			Data:      data,
			MimeType:  req.MediaMimeType,
			Filename:  req.MediaFilename,
			Caption:   req.Caption,
			ReplyToID: replyToMsgID,
		})

	case models.MessageTypeInteractive:
		formatted := formatInteractiveAsText(req)
		return client.SendText(ctx, gwCfg, session, to, formatted, replyToMsgID)

	case models.MessageTypeTemplate:
		if req.Template == nil {
			return "", fmt.Errorf("template is required")
		}
		return "", fmt.Errorf("Meta message templates require a Cloud API account")

	case models.MessageTypeFlow:
		return "", fmt.Errorf("WhatsApp Flows require a Cloud API account")

	default:
		return "", fmt.Errorf("unsupported message type for QR connection: %s", req.Type)
	}
}

func formatInteractiveAsText(req OutgoingMessageRequest) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(req.BodyText))
	if req.InteractiveType == "cta_url" && req.URL != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		if req.ButtonText != "" {
			b.WriteString(req.ButtonText)
			b.WriteString(": ")
		}
		b.WriteString(req.URL)
		return b.String()
	}
	if len(req.Buttons) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		for i, btn := range req.Buttons {
			b.WriteString(fmt.Sprintf("\n%d. %s", i+1, btn.Title))
		}
	}
	return b.String()
}

// testQRConnection checks live status on the QR gateway for TestAccountConnection.
func (a *App) testQRConnection(account *models.WhatsAppAccount) map[string]any {
	gwCfg, err := a.resolveQRGatewayConfig(account)
	if err != nil {
		return map[string]any{
			"success": false,
			"error":   err.Error(),
		}
	}

	info, err := a.qrClient().GetSessionStatus(context.Background(), gwCfg, account.GatewaySession)
	if err != nil {
		return map[string]any{
			"success": false,
			"error":   fmt.Sprintf("QR gateway connection failed: %s", err.Error()),
		}
	}

	a.syncAccountFromQRSession(account, info)
	connected := info.Status == waqr.StatusConnected
	resp := map[string]any{
		"success":              connected,
		"display_phone_number": info.PhoneNumber,
		"verified_name":        info.DisplayName,
		"account_mode":         "QR_GATEWAY",
		"gateway_status":       info.Status,
	}
	if !connected {
		resp["error"] = fmt.Sprintf("QR session is not connected (status: %s). Please scan the QR code or reconnect.", info.Status)
	}
	return resp
}
