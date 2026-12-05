package waqr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zerodha/logf"
)

// DefaultTimeout for gateway HTTP requests.
const DefaultTimeout = 30 * time.Second

// Client communicates with external WhatsApp Web QR gateways (WAHA, Evolution API, or generic).
type Client struct {
	HTTPClient *http.Client
	Log        logf.Logger
}

// New creates a new waqr Client with default timeout.
func New(log logf.Logger) *Client {
	return &Client{
		HTTPClient: &http.Client{Timeout: DefaultTimeout},
		Log:        log,
	}
}

// NormalizeProvider returns a supported provider name, defaulting to ProviderWAHA.
func NormalizeProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderEvolution:
		return ProviderEvolution
	case ProviderGeneric:
		return ProviderGeneric
	case ProviderWAHA, "":
		return ProviderWAHA
	default:
		return strings.ToLower(strings.TrimSpace(provider))
	}
}

// ExtractPhoneFromJID normalizes a WhatsApp JID (e.g. "919876543210:1@s.whatsapp.net" or
// "919876543210@c.us") to a bare phone number string. Group (@g.us) and LID (@lid) JIDs are returned intact.
func ExtractPhoneFromJID(jid string) string {
	jid = strings.TrimSpace(jid)
	if jid == "" {
		return ""
	}
	if strings.HasSuffix(jid, "@g.us") || strings.HasSuffix(jid, "@lid") {
		return jid
	}
	if idx := strings.Index(jid, "@"); idx != -1 {
		jid = jid[:idx]
	}
	if idx := strings.Index(jid, ":"); idx != -1 {
		jid = jid[:idx]
	}
	return strings.TrimPrefix(jid, "+")
}

// FormatWAHAJID formats a phone number or JID for WAHA APIs.
func FormatWAHAJID(phoneOrJID string) string {
	trimmed := strings.TrimSpace(phoneOrJID)
	if strings.Contains(trimmed, "@") {
		if strings.HasSuffix(trimmed, "@s.whatsapp.net") {
			return ExtractPhoneFromJID(trimmed) + "@c.us"
		}
		return trimmed
	}
	digits := stripNonPhoneChars(trimmed)
	return digits + "@c.us"
}

// FormatEvolutionNumber formats a phone number or JID for Evolution API v2.
func FormatEvolutionNumber(phoneOrJID string) string {
	trimmed := strings.TrimSpace(phoneOrJID)
	if strings.HasSuffix(trimmed, "@g.us") {
		return trimmed
	}
	return stripNonPhoneChars(ExtractPhoneFromJID(trimmed))
}

func stripNonPhoneChars(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return strings.TrimPrefix(s, "+")
	}
	return b.String()
}

func (c *Client) httpClient(cfg GatewayConfig) *http.Client {
	if cfg.HTTPClient != nil {
		return cfg.HTTPClient
	}
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: DefaultTimeout}
}

func (c *Client) doRequest(ctx context.Context, cfg GatewayConfig, method, endpoint string, body any) ([]byte, int, string, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return nil, 0, "", fmt.Errorf("gateway base URL is not configured")
	}

	fullURL := endpoint
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		if !strings.HasPrefix(endpoint, "/") {
			endpoint = "/" + endpoint
		}
		fullURL = base + endpoint
	}

	var reqBody io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, "", fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reqBody)
	if err != nil {
		return nil, 0, "", fmt.Errorf("failed to create gateway request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	applyAuthHeaders(req, cfg)

	resp, err := c.httpClient(cfg).Do(req)
	if err != nil {
		return nil, 0, "", fmt.Errorf("gateway request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, "", fmt.Errorf("failed to read gateway response: %w", err)
	}

	return respBody, resp.StatusCode, resp.Header.Get("Content-Type"), nil
}

func applyAuthHeaders(req *http.Request, cfg GatewayConfig) {
	if cfg.APIKey == "" {
		return
	}
	switch NormalizeProvider(cfg.Provider) {
	case ProviderEvolution:
		req.Header.Set("apikey", cfg.APIKey)
	case ProviderWAHA:
		req.Header.Set("X-Api-Key", cfg.APIKey)
	default:
		req.Header.Set("X-Api-Key", cfg.APIKey)
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
}

func requireSuccess(status int, body []byte, action string) error {
	if status >= 200 && status < 300 {
		return nil
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > 300 {
		msg = msg[:300]
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	return fmt.Errorf("%s failed (status %d): %s", action, status, msg)
}

// StartSession creates/starts a session on the gateway and configures its webhook callback URL.
func (c *Client) StartSession(ctx context.Context, cfg GatewayConfig, session, webhookURL string) (*SessionInfo, error) {
	provider := NormalizeProvider(cfg.Provider)
	switch provider {
	case ProviderWAHA:
		return c.startWAHASession(ctx, cfg, session, webhookURL)
	case ProviderEvolution:
		return c.startEvolutionSession(ctx, cfg, session, webhookURL)
	case ProviderGeneric:
		return c.startGenericSession(ctx, cfg, session, webhookURL)
	default:
		return nil, fmt.Errorf("unsupported QR gateway provider: %s", provider)
	}
}

func buildWAHASessionPayload(session, webhookURL, webhookSecret string) map[string]any {
	webhookCfg := map[string]any{
		"url":    webhookURL,
		"events": []string{"session.status", "message", "message.ack", "message.reaction"},
	}
	if webhookSecret != "" {
		webhookCfg["customHeaders"] = []map[string]string{
			{"name": "X-QR-Webhook-Secret", "value": webhookSecret},
		}
	}

	return map[string]any{
		"name":  session,
		"start": true,
		"config": map[string]any{
			"webhooks": []any{webhookCfg},
		},
	}
}

func isWAHACoreDefaultSessionError(status int, body []byte) bool {
	if status != http.StatusUnprocessableEntity && status != http.StatusForbidden {
		return false
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "default") && (strings.Contains(lower, "waha core") || strings.Contains(lower, "only"))
}

func (c *Client) startWAHASession(ctx context.Context, cfg GatewayConfig, session, webhookURL string) (*SessionInfo, error) {
	payload := buildWAHASessionPayload(session, webhookURL, cfg.WebhookSecret)

	body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/api/sessions", payload)
	if err != nil {
		return nil, err
	}

	// WAHA Core (free tier) only permits a single session named "default".
	if session != "default" && isWAHACoreDefaultSessionError(status, body) {
		session = "default"
		payload = buildWAHASessionPayload(session, webhookURL, cfg.WebhookSecret)
		body, status, _, err = c.doRequest(ctx, cfg, http.MethodPost, "/api/sessions", payload)
		if err != nil {
			return nil, err
		}
	}

	// WAHA returns 422/409 if the session already exists; in that case update/start it.
	if status == http.StatusConflict || status == http.StatusUnprocessableEntity {
		_, _, _, _ = c.doRequest(ctx, cfg, http.MethodPut, "/api/sessions/"+url.PathEscape(session), payload)
		startBody, startStatus, _, startErr := c.doRequest(ctx, cfg, http.MethodPost, "/api/sessions/"+url.PathEscape(session)+"/start", nil)
		if startErr != nil {
			return nil, startErr
		}
		if err := requireSuccess(startStatus, startBody, "start WAHA session"); err != nil {
			if startStatus == http.StatusConflict || startStatus == http.StatusUnprocessableEntity {
				if info, statusErr := c.GetQRCode(ctx, cfg, session); statusErr == nil {
					return info, nil
				}
			}
			return nil, err
		}
	} else if err := requireSuccess(status, body, "create WAHA session"); err != nil {
		return nil, err
	}

	return c.GetQRCode(ctx, cfg, session)
}

func (c *Client) startEvolutionSession(ctx context.Context, cfg GatewayConfig, session, webhookURL string) (*SessionInfo, error) {
	webhookCfg := map[string]any{
		"enabled":  true,
		"url":      webhookURL,
		"byEvents": false,
		"base64":   true,
		"events": []string{
			"QRCODE_UPDATED",
			"CONNECTION_UPDATE",
			"MESSAGES_UPSERT",
			"MESSAGES_UPDATE",
		},
	}
	if cfg.WebhookSecret != "" {
		webhookCfg["headers"] = map[string]string{
			"X-QR-Webhook-Secret": cfg.WebhookSecret,
		}
	}

	payload := map[string]any{
		"instanceName": session,
		"integration":  "WHATSAPP-BAILEYS",
		"qrcode":       true,
		"webhook":      webhookCfg,
	}

	body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/instance/create", payload)
	if err != nil {
		return nil, err
	}
	// If instance already exists (403/409), connect directly.
	if status == http.StatusConflict || status == http.StatusForbidden {
		return c.GetQRCode(ctx, cfg, session)
	}
	if err := requireSuccess(status, body, "create Evolution instance"); err != nil {
		return nil, err
	}

	var resp struct {
		Qrcode struct {
			Code   string `json:"code"`
			Base64 string `json:"base64"`
		} `json:"qrcode"`
	}
	_ = json.Unmarshal(body, &resp)

	info := &SessionInfo{
		Session: session,
		Status:  StatusScanQR,
		QRCode:  resp.Qrcode.Code,
		QRImage: normalizeQRImage(resp.Qrcode.Base64),
	}
	if info.QRCode == "" && info.QRImage == "" {
		return c.GetQRCode(ctx, cfg, session)
	}
	return info, nil
}

func (c *Client) startGenericSession(ctx context.Context, cfg GatewayConfig, session, webhookURL string) (*SessionInfo, error) {
	payload := map[string]any{
		"session":        session,
		"webhook_url":    webhookURL,
		"webhook_secret": cfg.WebhookSecret,
	}
	body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/sessions", payload)
	if err != nil {
		return nil, err
	}
	if err := requireSuccess(status, body, "start generic session"); err != nil {
		return nil, err
	}
	return parseGenericSessionInfo(session, body)
}

// GetSessionStatus checks the current status and connected identity of a session.
func (c *Client) GetSessionStatus(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		return c.getWAHASessionStatus(ctx, cfg, session)
	case ProviderEvolution:
		return c.getEvolutionSessionStatus(ctx, cfg, session)
	case ProviderGeneric:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, "/sessions/"+url.PathEscape(session), nil)
		if err != nil {
			return nil, err
		}
		if err := requireSuccess(status, body, "get session status"); err != nil {
			return nil, err
		}
		return parseGenericSessionInfo(session, body)
	default:
		return nil, fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

func (c *Client) getWAHASessionStatus(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, "/api/sessions/"+url.PathEscape(session), nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return &SessionInfo{Session: session, Status: StatusDisconnected}, nil
	}
	if err := requireSuccess(status, body, "get WAHA session"); err != nil {
		return nil, err
	}

	var resp struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Me     *struct {
			ID       string `json:"id"`
			PushName string `json:"pushName"`
		} `json:"me"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse WAHA session response: %w", err)
	}

	info := &SessionInfo{
		Session: session,
		Status:  mapWAHAStatus(resp.Status),
	}
	if resp.Me != nil {
		info.PhoneNumber = ExtractPhoneFromJID(resp.Me.ID)
		info.DisplayName = resp.Me.PushName
	}
	return info, nil
}

func (c *Client) getEvolutionSessionStatus(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, "/instance/connectionState/"+url.PathEscape(session), nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return &SessionInfo{Session: session, Status: StatusDisconnected}, nil
	}
	if err := requireSuccess(status, body, "get Evolution connection state"); err != nil {
		return nil, err
	}

	var resp struct {
		Instance struct {
			InstanceName string `json:"instanceName"`
			State        string `json:"state"`
		} `json:"instance"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse Evolution connection state: %w", err)
	}

	return &SessionInfo{
		Session: session,
		Status:  mapEvolutionStatus(resp.Instance.State),
	}, nil
}

// GetQRCode fetches the live QR code (if awaiting scan) and current status.
func (c *Client) GetQRCode(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		return c.getWAHAQRCode(ctx, cfg, session)
	case ProviderEvolution:
		return c.getEvolutionQRCode(ctx, cfg, session)
	case ProviderGeneric:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, "/sessions/"+url.PathEscape(session)+"/qr", nil)
		if err != nil {
			return nil, err
		}
		if err := requireSuccess(status, body, "get generic QR code"); err != nil {
			return nil, err
		}
		return parseGenericSessionInfo(session, body)
	default:
		return nil, fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

func (c *Client) getWAHAQRCode(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	info, err := c.getWAHASessionStatus(ctx, cfg, session)
	if err != nil {
		return nil, err
	}
	if info.Status != StatusScanQR {
		return info, nil
	}

	// Fetch image representation from WAHA.
	body, status, contentType, err := c.doRequest(ctx, cfg, http.MethodGet, "/api/"+url.PathEscape(session)+"/auth/qr?format=image", nil)
	if err == nil && status >= 200 && status < 300 {
		if strings.HasPrefix(contentType, "image/") {
			info.QRImage = fmt.Sprintf("data:%s;base64,%s", strings.Split(contentType, ";")[0], base64.StdEncoding.EncodeToString(body))
		} else {
			var qrResp struct {
				Mimetype string `json:"mimetype"`
				Data     string `json:"data"`
				Value    string `json:"value"`
			}
			if json.Unmarshal(body, &qrResp) == nil {
				if qrResp.Data != "" {
					mime := qrResp.Mimetype
					if mime == "" {
						mime = "image/png"
					}
					if strings.HasPrefix(qrResp.Data, "data:") {
						info.QRImage = qrResp.Data
					} else {
						info.QRImage = fmt.Sprintf("data:%s;base64,%s", mime, qrResp.Data)
					}
				}
				if qrResp.Value != "" {
					info.QRCode = qrResp.Value
				}
			}
		}
	}

	// Also fetch raw QR string if not yet populated so frontend can render crisp SVG.
	if info.QRCode == "" {
		rawBody, rawStatus, _, rawErr := c.doRequest(ctx, cfg, http.MethodGet, "/api/"+url.PathEscape(session)+"/auth/qr?format=raw", nil)
		if rawErr == nil && rawStatus >= 200 && rawStatus < 300 {
			var rawResp struct {
				Value string `json:"value"`
			}
			if json.Unmarshal(rawBody, &rawResp) == nil && rawResp.Value != "" {
				info.QRCode = rawResp.Value
			}
		}
	}

	return info, nil
}

func (c *Client) getEvolutionQRCode(ctx context.Context, cfg GatewayConfig, session string) (*SessionInfo, error) {
	statusInfo, err := c.getEvolutionSessionStatus(ctx, cfg, session)
	if err == nil && statusInfo.Status == StatusConnected {
		return statusInfo, nil
	}

	body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, "/instance/connect/"+url.PathEscape(session), nil)
	if err != nil {
		return nil, err
	}
	if err := requireSuccess(status, body, "get Evolution QR code"); err != nil {
		return nil, err
	}

	var resp struct {
		Code     string `json:"code"`
		Base64   string `json:"base64"`
		Instance struct {
			State string `json:"state"`
		} `json:"instance"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse Evolution connect response: %w", err)
	}

	mapped := StatusScanQR
	if resp.Instance.State != "" {
		mapped = mapEvolutionStatus(resp.Instance.State)
	}
	return &SessionInfo{
		Session: session,
		Status:  mapped,
		QRCode:  resp.Code,
		QRImage: normalizeQRImage(resp.Base64),
	}, nil
}

// DisconnectSession stops the gateway session without unlinking the device.
func (c *Client) DisconnectSession(ctx context.Context, cfg GatewayConfig, session string) error {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/api/sessions/"+url.PathEscape(session)+"/stop", nil)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "stop WAHA session")
	case ProviderEvolution:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodDelete, "/instance/logout/"+url.PathEscape(session), nil)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "disconnect Evolution instance")
	case ProviderGeneric:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/sessions/"+url.PathEscape(session)+"/disconnect", nil)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "disconnect generic session")
	default:
		return fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// LogoutSession logs out and unlinks the WhatsApp device from the gateway session.
func (c *Client) LogoutSession(ctx context.Context, cfg GatewayConfig, session string) error {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/api/sessions/"+url.PathEscape(session)+"/logout", nil)
		if err != nil {
			return err
		}
		if status == http.StatusNotFound {
			return nil
		}
		return requireSuccess(status, body, "logout WAHA session")
	case ProviderEvolution:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodDelete, "/instance/logout/"+url.PathEscape(session), nil)
		if err != nil {
			return err
		}
		if status == http.StatusNotFound {
			return nil
		}
		return requireSuccess(status, body, "logout Evolution instance")
	case ProviderGeneric:
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/sessions/"+url.PathEscape(session)+"/logout", nil)
		if err != nil {
			return err
		}
		if status == http.StatusNotFound {
			return nil
		}
		return requireSuccess(status, body, "logout generic session")
	default:
		return fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// ResolvePhoneFromLID resolves a WhatsApp @lid JID to a bare phone number via WAHA's LIDs API.
func (c *Client) ResolvePhoneFromLID(ctx context.Context, cfg GatewayConfig, session, lid string) (string, error) {
	if NormalizeProvider(cfg.Provider) != ProviderWAHA || session == "" || lid == "" {
		return "", nil
	}
	if !strings.Contains(lid, "@") {
		lid = lid + "@lid"
	}
	endpoint := "/api/" + url.PathEscape(session) + "/lids/" + url.PathEscape(lid)
	body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", nil
	}
	var resp struct {
		PN string `json:"pn"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.PN == "" {
		return "", nil
	}
	return ExtractPhoneFromJID(resp.PN), nil
}

func (c *Client) resolveWAHAFallbackChatID(ctx context.Context, cfg GatewayConfig, session, to string) (string, bool) {
	digits := stripNonPhoneChars(ExtractPhoneFromJID(to))
	if digits == "" {
		return "", false
	}

	// 1. Check if the stored identifier is actually a bare LID (missing @lid suffix).
	lidEndpoint := "/api/" + url.PathEscape(session) + "/lids/" + url.PathEscape(digits+"@lid")
	if body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, lidEndpoint, nil); err == nil && status >= 200 && status < 300 {
		var resp struct {
			LID string `json:"lid"`
			PN  string `json:"pn"`
		}
		if json.Unmarshal(body, &resp) == nil {
			if resp.PN != "" {
				return resp.PN, true
			}
			if resp.LID != "" {
				return resp.LID, true
			}
		}
	}

	// 2. Check phone -> LID mapping in WAHA.
	pnEndpoint := "/api/" + url.PathEscape(session) + "/lids/pn/" + url.PathEscape(digits+"@c.us")
	if body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, pnEndpoint, nil); err == nil && status >= 200 && status < 300 {
		var resp struct {
			LID string `json:"lid"`
		}
		if json.Unmarshal(body, &resp) == nil && resp.LID != "" {
			return resp.LID, true
		}
	}

	// 3. Query check-exists, which forces WhatsApp Web to resolve and return the chatId (pn or @lid).
	checkEndpoint := "/api/contacts/check-exists?phone=" + url.QueryEscape(digits) + "&session=" + url.QueryEscape(session)
	if body, status, _, err := c.doRequest(ctx, cfg, http.MethodGet, checkEndpoint, nil); err == nil && status >= 200 && status < 300 {
		var resp struct {
			NumberExists bool   `json:"numberExists"`
			ChatID       string `json:"chatId"`
		}
		if json.Unmarshal(body, &resp) == nil && resp.NumberExists && resp.ChatID != "" {
			return resp.ChatID, true
		}
	}

	return "", false
}

func (c *Client) postWAHAWithLIDRetry(ctx context.Context, cfg GatewayConfig, session, to, endpoint string, payload map[string]any, action string) (string, error) {
	body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, endpoint, payload)
	if err != nil {
		return "", err
	}
	if status >= 400 && strings.Contains(strings.ToLower(string(body)), "no lid for user") {
		if resolvedChatID, ok := c.resolveWAHAFallbackChatID(ctx, cfg, session, to); ok && resolvedChatID != payload["chatId"] {
			payload["chatId"] = resolvedChatID
			body, status, _, err = c.doRequest(ctx, cfg, http.MethodPost, endpoint, payload)
			if err != nil {
				return "", err
			}
		}
	}
	if err := requireSuccess(status, body, action); err != nil {
		return "", err
	}
	return extractSentMessageID(body), nil
}

// SendText sends a plain text message (optionally quoting replyToID).
func (c *Client) SendText(ctx context.Context, cfg GatewayConfig, session, to, text, replyToID string) (string, error) {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		payload := map[string]any{
			"session": session,
			"chatId":  FormatWAHAJID(to),
			"text":    text,
		}
		if replyToID != "" {
			payload["reply_to"] = replyToID
		}
		return c.postWAHAWithLIDRetry(ctx, cfg, session, to, "/api/sendText", payload, "send WAHA text")

	case ProviderEvolution:
		payload := map[string]any{
			"number": FormatEvolutionNumber(to),
			"text":   text,
		}
		if replyToID != "" {
			payload["quoted"] = map[string]any{
				"key": map[string]any{"id": replyToID},
			}
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/message/sendText/"+url.PathEscape(session), payload)
		if err != nil {
			return "", err
		}
		if err := requireSuccess(status, body, "send Evolution text"); err != nil {
			return "", err
		}
		return extractSentMessageID(body), nil

	case ProviderGeneric:
		payload := map[string]any{
			"session":  session,
			"to":       ExtractPhoneFromJID(to),
			"text":     text,
			"reply_to": replyToID,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/messages/text", payload)
		if err != nil {
			return "", err
		}
		if err := requireSuccess(status, body, "send generic text"); err != nil {
			return "", err
		}
		return extractSentMessageID(body), nil

	default:
		return "", fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// SendMedia sends an image, video, audio, or document message.
func (c *Client) SendMedia(ctx context.Context, cfg GatewayConfig, session string, req SendMediaRequest) (string, error) {
	b64Data := base64.StdEncoding.EncodeToString(req.Data)

	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		endpoint := "/api/sendFile"
		switch req.MediaType {
		case "image":
			endpoint = "/api/sendImage"
		case "video":
			endpoint = "/api/sendVideo"
		case "audio":
			endpoint = "/api/sendVoice"
		}
		fileObj := map[string]any{
			"mimetype": req.MimeType,
			"data":     b64Data,
		}
		if req.Filename != "" {
			fileObj["filename"] = req.Filename
		}
		payload := map[string]any{
			"session": session,
			"chatId":  FormatWAHAJID(req.To),
			"file":    fileObj,
		}
		if req.Caption != "" && req.MediaType != "audio" {
			payload["caption"] = req.Caption
		}
		if req.ReplyToID != "" {
			payload["reply_to"] = req.ReplyToID
		}
		return c.postWAHAWithLIDRetry(ctx, cfg, session, req.To, endpoint, payload, "send WAHA media")

	case ProviderEvolution:
		if req.MediaType == "audio" {
			payload := map[string]any{
				"number": FormatEvolutionNumber(req.To),
				"audio":  b64Data,
			}
			body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/message/sendWhatsAppAudio/"+url.PathEscape(session), payload)
			if err != nil {
				return "", err
			}
			if err := requireSuccess(status, body, "send Evolution audio"); err != nil {
				return "", err
			}
			return extractSentMessageID(body), nil
		}
		payload := map[string]any{
			"number":    FormatEvolutionNumber(req.To),
			"mediatype": req.MediaType,
			"mimetype":  req.MimeType,
			"media":     b64Data,
			"caption":   req.Caption,
			"fileName":  req.Filename,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/message/sendMedia/"+url.PathEscape(session), payload)
		if err != nil {
			return "", err
		}
		if err := requireSuccess(status, body, "send Evolution media"); err != nil {
			return "", err
		}
		return extractSentMessageID(body), nil

	case ProviderGeneric:
		payload := map[string]any{
			"session":   session,
			"to":        ExtractPhoneFromJID(req.To),
			"type":      req.MediaType,
			"data":      b64Data,
			"mime_type": req.MimeType,
			"filename":  req.Filename,
			"caption":   req.Caption,
			"reply_to":  req.ReplyToID,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/messages/media", payload)
		if err != nil {
			return "", err
		}
		if err := requireSuccess(status, body, "send generic media"); err != nil {
			return "", err
		}
		return extractSentMessageID(body), nil

	default:
		return "", fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// SendReaction reacts (or removes reaction when emoji == "") to a message.
func (c *Client) SendReaction(ctx context.Context, cfg GatewayConfig, session, to, messageID, emoji string) error {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		payload := map[string]any{
			"session":   session,
			"messageId": messageID,
			"reaction":  emoji,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPut, "/api/reaction", payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "send WAHA reaction")

	case ProviderEvolution:
		payload := map[string]any{
			"key": map[string]any{
				"remoteJid": FormatEvolutionNumber(to) + "@s.whatsapp.net",
				"id":        messageID,
			},
			"reaction": emoji,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/message/sendReaction/"+url.PathEscape(session), payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "send Evolution reaction")

	case ProviderGeneric:
		payload := map[string]any{
			"session":    session,
			"to":         ExtractPhoneFromJID(to),
			"message_id": messageID,
			"emoji":      emoji,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/messages/reaction", payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "send generic reaction")

	default:
		return fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// MarkRead sends a read receipt for a message.
func (c *Client) MarkRead(ctx context.Context, cfg GatewayConfig, session, to, messageID string) error {
	switch NormalizeProvider(cfg.Provider) {
	case ProviderWAHA:
		payload := map[string]any{
			"session": session,
			"chatId":  FormatWAHAJID(to),
		}
		if messageID != "" {
			payload["messageId"] = messageID
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/api/sendSeen", payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "WAHA sendSeen")

	case ProviderEvolution:
		payload := map[string]any{
			"readMessages": []map[string]any{
				{
					"remoteJid": FormatEvolutionNumber(to) + "@s.whatsapp.net",
					"id":        messageID,
				},
			},
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/chat/markMessageAsRead/"+url.PathEscape(session), payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "Evolution markMessageAsRead")

	case ProviderGeneric:
		payload := map[string]any{
			"session":    session,
			"to":         ExtractPhoneFromJID(to),
			"message_id": messageID,
		}
		body, status, _, err := c.doRequest(ctx, cfg, http.MethodPost, "/messages/read", payload)
		if err != nil {
			return err
		}
		return requireSuccess(status, body, "generic mark read")

	default:
		return fmt.Errorf("unsupported QR gateway provider: %s", cfg.Provider)
	}
}

// DownloadMedia fetches media bytes from a gateway media URL using the gateway's auth headers.
func (c *Client) DownloadMedia(ctx context.Context, cfg GatewayConfig, mediaURL string) ([]byte, string, error) {
	body, status, contentType, err := c.doRequest(ctx, cfg, http.MethodGet, mediaURL, nil)
	if err != nil {
		return nil, "", err
	}
	if err := requireSuccess(status, body, "download gateway media"); err != nil {
		return nil, "", err
	}
	return body, strings.Split(contentType, ";")[0], nil
}

func parseGenericSessionInfo(session string, body []byte) (*SessionInfo, error) {
	var resp struct {
		Session     string `json:"session"`
		Status      string `json:"status"`
		QR          string `json:"qr"`
		QRCode      string `json:"qr_code"`
		QRBase64    string `json:"qr_base64"`
		QRImage     string `json:"qr_image"`
		PhoneNumber string `json:"phone_number"`
		DisplayName string `json:"display_name"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse session response: %w", err)
	}
	qr := resp.QRCode
	if qr == "" {
		qr = resp.QR
	}
	qrImg := resp.QRImage
	if qrImg == "" {
		qrImg = resp.QRBase64
	}
	if resp.Session != "" {
		session = resp.Session
	}
	return &SessionInfo{
		Session:     session,
		Status:      normalizeGenericStatus(resp.Status),
		QRCode:      qr,
		QRImage:     normalizeQRImage(qrImg),
		PhoneNumber: ExtractPhoneFromJID(resp.PhoneNumber),
		DisplayName: resp.DisplayName,
	}, nil
}

func normalizeQRImage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "data:") {
		return raw
	}
	return "data:image/png;base64," + raw
}

func mapWAHAStatus(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "WORKING":
		return StatusConnected
	case "SCAN_QR_CODE":
		return StatusScanQR
	case "STARTING":
		return StatusStarting
	case "FAILED":
		return StatusFailed
	case "STOPPED":
		return StatusDisconnected
	default:
		return StatusDisconnected
	}
}

func mapEvolutionStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "open", "connected":
		return StatusConnected
	case "connecting", "qrcode":
		return StatusScanQR
	case "close", "closed", "disconnected":
		return StatusDisconnected
	default:
		return StatusStarting
	}
}

func normalizeGenericStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "connected", "working", "open", "active":
		return StatusConnected
	case "scan_qr", "scan_qr_code", "qr", "qrcode", "pending_qr":
		return StatusScanQR
	case "starting", "connecting":
		return StatusStarting
	case "failed", "error":
		return StatusFailed
	default:
		return StatusDisconnected
	}
}

func extractSentMessageID(body []byte) string {
	var resp struct {
		ID        string `json:"id"`
		MessageID string `json:"message_id"`
		Key       *struct {
			ID string `json:"id"`
		} `json:"key"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ""
	}
	if resp.Key != nil && resp.Key.ID != "" {
		return resp.Key.ID
	}
	if resp.MessageID != "" {
		return resp.MessageID
	}
	return resp.ID
}
