package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/shridarpatil/whatomate/internal/crypto"
	"github.com/shridarpatil/whatomate/internal/integrations"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

// CreateIntegrationConnectionRequest creates or configures a tenant integration connection.
type CreateIntegrationConnectionRequest struct {
	ConnectorKey  string                   `json:"connector_key"`
	DisplayName   string                   `json:"display_name"`
	BaseURL       string                   `json:"base_url"`
	APIVersion    string                   `json:"api_version"`
	Credentials   integrations.Credentials `json:"credentials"`
	Capabilities  []string                 `json:"capabilities"`
	ModuleAccess  map[string]any           `json:"module_access"`
	FieldMappings map[string]any           `json:"field_mappings"`
}

// UpdateIntegrationConnectionRequest updates an existing tenant integration connection.
type UpdateIntegrationConnectionRequest struct {
	DisplayName   *string                   `json:"display_name"`
	Status        *string                   `json:"status"`
	BaseURL       *string                   `json:"base_url"`
	APIVersion    *string                   `json:"api_version"`
	Credentials   *integrations.Credentials `json:"credentials"`
	Capabilities  []string                  `json:"capabilities"`
	ModuleAccess  map[string]any            `json:"module_access"`
	FieldMappings map[string]any            `json:"field_mappings"`
}

func defaultModuleAccess(def integrations.ConnectorDefinition, caps []string) models.JSONB {
	access := models.JSONB{}
	for _, mod := range def.RecommendedModules {
		if mod == "sales_agent" {
			access[mod] = caps
		} else {
			var readOnly []string
			for _, c := range caps {
				if strings.HasSuffix(c, ".read") {
					readOnly = append(readOnly, c)
				}
			}
			access[mod] = readOnly
		}
	}
	return access
}

func sanitizeConnection(conn models.IntegrationConnection) models.IntegrationConnection {
	conn.HasCredentials = conn.EncryptedCredentials != ""
	conn.EncryptedCredentials = ""
	return conn
}

func (a *App) encryptCredentials(creds integrations.Credentials) (string, error) {
	raw, err := json.Marshal(creds)
	if err != nil {
		return "", err
	}
	if string(raw) == "{}" {
		return "", nil
	}
	return crypto.Encrypt(string(raw), a.Config.App.EncryptionKey)
}

func (a *App) decryptCredentials(encrypted string) (integrations.Credentials, error) {
	var creds integrations.Credentials
	if strings.TrimSpace(encrypted) == "" {
		return creds, nil
	}
	plain, err := crypto.Decrypt(encrypted, a.Config.App.EncryptionKey)
	if err != nil {
		return creds, err
	}
	if err := json.Unmarshal([]byte(plain), &creds); err != nil {
		return creds, err
	}
	return creds, nil
}

// ListIntegrationConnectors returns the published Integration Hub connector catalogue.
func (a *App) ListIntegrationConnectors(r *fastglue.Request) error {
	_, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionRead},
		Perm{models.ResourceSettingsChatbot, models.ActionRead},
		Perm{models.ResourceChatbotAI, models.ActionRead},
	)
	if err != nil {
		return nil
	}

	return r.SendEnvelope(map[string]any{
		"connectors": integrations.DefaultCatalogue(),
	})
}

// ListIntegrationConnections returns all integration connections for the active organization.
func (a *App) ListIntegrationConnections(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionRead},
		Perm{models.ResourceSettingsChatbot, models.ActionRead},
		Perm{models.ResourceChatbotAI, models.ActionRead},
	)
	if err != nil {
		return nil
	}

	var conns []models.IntegrationConnection
	if err := a.DB.Where("organization_id = ?", orgID).Order("created_at DESC").Find(&conns).Error; err != nil {
		a.Log.Error("Failed to list integration connections", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list integrations", nil, "")
	}

	for i := range conns {
		conns[i] = sanitizeConnection(conns[i])
	}

	return r.SendEnvelope(map[string]any{
		"connections": conns,
	})
}

// CreateIntegrationConnection creates a new tenant-scoped integration connection with encrypted credentials.
func (a *App) CreateIntegrationConnection(r *fastglue.Request) error {
	orgID, userID, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionWrite},
		Perm{models.ResourceSettingsChatbot, models.ActionWrite},
	)
	if err != nil {
		return nil
	}

	var req CreateIntegrationConnectionRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	def, ok := integrations.FindConnector(strings.TrimSpace(req.ConnectorKey))
	if !ok {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Unsupported connector_key", nil, "")
	}
	if def.Status == "planned" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "This connector is on the roadmap and not yet available", nil, "")
	}

	baseURL, err := integrations.NormalizeBaseURL(def.Key, req.BaseURL)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = def.Name
	}

	apiVersion := strings.TrimSpace(req.APIVersion)
	if apiVersion == "" {
		apiVersion = def.DefaultAPIVersion
	}

	caps := req.Capabilities
	if len(caps) == 0 {
		caps = def.Capabilities
	}

	moduleAccess := models.JSONB(req.ModuleAccess)
	if len(moduleAccess) == 0 {
		moduleAccess = defaultModuleAccess(def, caps)
	}

	encCreds, err := a.encryptCredentials(req.Credentials)
	if err != nil {
		a.Log.Error("Failed to encrypt integration credentials", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to secure credentials", nil, "")
	}

	conn := models.IntegrationConnection{
		OrganizationID:       orgID,
		ConnectorKey:         def.Key,
		DisplayName:          displayName,
		Status:               "pending",
		AuthType:             def.AuthType,
		BaseURL:              baseURL,
		APIVersion:           apiVersion,
		EncryptedCredentials: encCreds,
		Capabilities:         models.StringArray(caps),
		ModuleAccess:         moduleAccess,
		FieldMappings:        models.JSONB(req.FieldMappings),
		CreatedBy:            &userID,
	}

	if err := a.DB.Create(&conn).Error; err != nil {
		a.Log.Error("Failed to create integration connection", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create connection", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"connection": sanitizeConnection(conn),
	})
}

// UpdateIntegrationConnection updates settings, credentials, capabilities, or module grants.
func (a *App) UpdateIntegrationConnection(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionWrite},
		Perm{models.ResourceSettingsChatbot, models.ActionWrite},
	)
	if err != nil {
		return nil
	}

	connID, err := parsePathUUID(r, "id", "connection")
	if err != nil {
		return nil
	}

	conn, err := findByIDAndOrg[models.IntegrationConnection](a.DB, r, connID, orgID, "Integration connection")
	if err != nil {
		return nil
	}

	var req UpdateIntegrationConnectionRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		conn.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Status != nil {
		switch *req.Status {
		case "active", "paused", "pending", "disconnected":
			conn.Status = *req.Status
		default:
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid connection status", nil, "")
		}
	}
	if req.BaseURL != nil {
		normalized, err := integrations.NormalizeBaseURL(conn.ConnectorKey, *req.BaseURL)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
		}
		conn.BaseURL = normalized
	}
	if req.APIVersion != nil {
		conn.APIVersion = strings.TrimSpace(*req.APIVersion)
	}
	if req.Credentials != nil {
		enc, err := a.encryptCredentials(*req.Credentials)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to encrypt credentials", nil, "")
		}
		if enc != "" {
			conn.EncryptedCredentials = enc
		}
	}
	if req.Capabilities != nil {
		conn.Capabilities = models.StringArray(req.Capabilities)
	}
	if req.ModuleAccess != nil {
		conn.ModuleAccess = models.JSONB(req.ModuleAccess)
	}
	if req.FieldMappings != nil {
		conn.FieldMappings = models.JSONB(req.FieldMappings)
	}

	if err := a.DB.Save(&conn).Error; err != nil {
		a.Log.Error("Failed to update integration connection", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update connection", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"connection": sanitizeConnection(*conn),
	})
}

// DeleteIntegrationConnection disconnects and removes a connection and its synced records.
func (a *App) DeleteIntegrationConnection(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionWrite},
		Perm{models.ResourceSettingsChatbot, models.ActionWrite},
	)
	if err != nil {
		return nil
	}

	connID, err := parsePathUUID(r, "id", "connection")
	if err != nil {
		return nil
	}

	conn, err := findByIDAndOrg[models.IntegrationConnection](a.DB, r, connID, orgID, "Integration connection")
	if err != nil {
		return nil
	}

	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("organization_id = ? AND connection_id = ?", orgID, conn.ID).Delete(&models.IntegrationProduct{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND connection_id = ?", orgID, conn.ID).Delete(&models.IntegrationOrder{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND connection_id = ?", orgID, conn.ID).Delete(&models.IntegrationSyncJob{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", orgID, conn.ID).Delete(&models.IntegrationConnection{}).Error
	})
	if err != nil {
		a.Log.Error("Failed to delete integration connection", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to disconnect integration", nil, "")
	}

	return r.SendEnvelope(map[string]any{"deleted": true})
}

// TestIntegrationConnection tests live credentials against the external provider.
func (a *App) TestIntegrationConnection(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionWrite},
		Perm{models.ResourceSettingsChatbot, models.ActionWrite},
	)
	if err != nil {
		return nil
	}

	connID, err := parsePathUUID(r, "id", "connection")
	if err != nil {
		return nil
	}

	conn, err := findByIDAndOrg[models.IntegrationConnection](a.DB, r, connID, orgID, "Integration connection")
	if err != nil {
		return nil
	}

	creds, err := a.decryptCredentials(conn.EncryptedCredentials)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to decrypt credentials", nil, "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res, testErr := integrations.TestConnection(ctx, a.HTTPClient, conn.ConnectorKey, conn.BaseURL, conn.APIVersion, creds)
	if testErr != nil {
		conn.Status = "error"
		conn.LastError = testErr.Error()
		_ = a.DB.Save(&conn).Error
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, testErr.Error(), map[string]any{
			"connection": sanitizeConnection(*conn),
		}, "")
	}

	conn.Status = "active"
	conn.LastError = ""
	if res.ExternalAccountID != "" {
		conn.ExternalAccountID = res.ExternalAccountID
	}
	_ = a.DB.Save(&conn).Error

	return r.SendEnvelope(map[string]any{
		"result":     res,
		"connection": sanitizeConnection(*conn),
	})
}

// SyncIntegrationConnection fetches products and orders from the provider into normalized tables.
func (a *App) SyncIntegrationConnection(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionWrite},
		Perm{models.ResourceSettingsChatbot, models.ActionWrite},
	)
	if err != nil {
		return nil
	}

	connID, err := parsePathUUID(r, "id", "connection")
	if err != nil {
		return nil
	}

	conn, err := findByIDAndOrg[models.IntegrationConnection](a.DB, r, connID, orgID, "Integration connection")
	if err != nil {
		return nil
	}

	creds, err := a.decryptCredentials(conn.EncryptedCredentials)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to decrypt credentials", nil, "")
	}

	startedAt := time.Now()
	job := models.IntegrationSyncJob{
		OrganizationID: orgID,
		ConnectionID:   conn.ID,
		Resource:       "all",
		Status:         "running",
		StartedAt:      startedAt,
	}
	_ = a.DB.Create(&job).Error

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	products, orders, syncErr := integrations.SyncConnector(ctx, a.HTTPClient, conn.ConnectorKey, conn.BaseURL, conn.APIVersion, creds)
	now := time.Now()
	if syncErr != nil {
		job.Status = "failed"
		job.ErrorMessage = syncErr.Error()
		job.CompletedAt = &now
		_ = a.DB.Save(&job).Error

		conn.LastSyncAt = &now
		conn.LastSyncStatus = "failed"
		conn.LastError = syncErr.Error()
		_ = a.DB.Save(&conn).Error
		return r.SendErrorEnvelope(fasthttp.StatusBadGateway, syncErr.Error(), map[string]any{
			"job":        job,
			"connection": sanitizeConnection(*conn),
		}, "")
	}

	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("organization_id = ? AND connection_id = ?", orgID, conn.ID).Delete(&models.IntegrationProduct{}).Error; err != nil {
			return err
		}
		if len(products) > 0 {
			rows := make([]models.IntegrationProduct, 0, len(products))
			for _, p := range products {
				rows = append(rows, models.IntegrationProduct{
					OrganizationID: orgID,
					ConnectionID:   conn.ID,
					ConnectorKey:   conn.ConnectorKey,
					ExternalID:     p.ExternalID,
					SKU:            p.SKU,
					Title:          p.Title,
					Category:       p.Category,
					Price:          p.Price,
					Currency:       p.Currency,
					InventoryQty:   p.InventoryQty,
					Status:         p.Status,
					SyncedAt:       now,
				})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("organization_id = ? AND connection_id = ?", orgID, conn.ID).Delete(&models.IntegrationOrder{}).Error; err != nil {
			return err
		}
		if len(orders) > 0 {
			rows := make([]models.IntegrationOrder, 0, len(orders))
			for _, o := range orders {
				rows = append(rows, models.IntegrationOrder{
					OrganizationID:    orgID,
					ConnectionID:      conn.ID,
					ConnectorKey:      conn.ConnectorKey,
					ExternalID:        o.ExternalID,
					OrderNumber:       o.OrderNumber,
					CustomerName:      o.CustomerName,
					ItemsSummary:      o.ItemsSummary,
					TotalPrice:        o.TotalPrice,
					Currency:          o.Currency,
					FulfillmentStatus: o.FulfillmentStatus,
					FinancialStatus:   o.FinancialStatus,
					TrackingNumber:    o.TrackingNumber,
					SyncedAt:          now,
				})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save synced records", nil, "")
	}

	totalSynced := len(products) + len(orders)
	job.Status = "completed"
	job.ItemsSynced = totalSynced
	job.CompletedAt = &now
	_ = a.DB.Save(&job).Error

	conn.Status = "active"
	conn.LastSyncAt = &now
	conn.LastSyncStatus = "completed"
	conn.LastError = ""
	_ = a.DB.Save(&conn).Error

	return r.SendEnvelope(map[string]any{
		"job":             job,
		"connection":      sanitizeConnection(*conn),
		"products_synced": len(products),
		"orders_synced":   len(orders),
	})
}

// ListIntegrationSyncJobs returns recent sync jobs for a connection.
func (a *App) ListIntegrationSyncJobs(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionRead},
		Perm{models.ResourceSettingsChatbot, models.ActionRead},
		Perm{models.ResourceChatbotAI, models.ActionRead},
	)
	if err != nil {
		return nil
	}

	connID, err := parsePathUUID(r, "id", "connection")
	if err != nil {
		return nil
	}

	var jobs []models.IntegrationSyncJob
	if err := a.DB.Where("organization_id = ? AND connection_id = ?", orgID, connID).
		Order("started_at DESC").Limit(50).Find(&jobs).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list sync jobs", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"sync_jobs": jobs,
	})
}

// ListNormalizedProducts returns synced products for the active organization.
func (a *App) ListNormalizedProducts(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionRead},
		Perm{models.ResourceSettingsChatbot, models.ActionRead},
		Perm{models.ResourceChatbotAI, models.ActionRead},
	)
	if err != nil {
		return nil
	}

	search := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("search")))
	query := a.DB.Where("organization_id = ?", orgID)
	if search != "" {
		like := "%" + search + "%"
		query = query.Where("title ILIKE ? OR sku ILIKE ?", like, like)
	}

	var products []models.IntegrationProduct
	if err := query.Order("synced_at DESC").Limit(100).Find(&products).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list products", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"products": products,
	})
}

// ListNormalizedOrders returns synced orders for the active organization.
func (a *App) ListNormalizedOrders(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyAuth(r,
		Perm{models.ResourceSettingsGeneral, models.ActionRead},
		Perm{models.ResourceSettingsChatbot, models.ActionRead},
		Perm{models.ResourceChatbotAI, models.ActionRead},
	)
	if err != nil {
		return nil
	}

	var orders []models.IntegrationOrder
	if err := a.DB.Where("organization_id = ?", orgID).
		Order("synced_at DESC").Limit(100).Find(&orders).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list orders", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"orders": orders,
	})
}
