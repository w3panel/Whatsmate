package models

import (
	"time"

	"github.com/google/uuid"
)

// IntegrationConnection stores a tenant-scoped third-party connection (Shopify, WooCommerce, ERP, CRM, etc.).
type IntegrationConnection struct {
	BaseModel
	OrganizationID       uuid.UUID   `gorm:"type:uuid;index;not null" json:"organization_id"`
	ConnectorKey         string      `gorm:"size:64;index;not null" json:"connector_key"`
	DisplayName          string      `gorm:"size:160;not null" json:"display_name"`
	Status               string      `gorm:"size:32;default:'pending';index" json:"status"` // pending, active, paused, error, disconnected
	AuthType             string      `gorm:"size:32;default:'api_token'" json:"auth_type"`
	BaseURL              string      `gorm:"size:500" json:"base_url"`
	APIVersion           string      `gorm:"size:32" json:"api_version"`
	ExternalAccountID    string      `gorm:"size:160" json:"external_account_id"`
	EncryptedCredentials string      `gorm:"type:text" json:"-"`
	HasCredentials       bool        `gorm:"-" json:"has_credentials"`
	Capabilities         StringArray `gorm:"type:jsonb;default:'[]'" json:"capabilities"`
	ModuleAccess         JSONB       `gorm:"type:jsonb;default:'{}'" json:"module_access"`
	FieldMappings        JSONB       `gorm:"type:jsonb;default:'{}'" json:"field_mappings"`
	LastSyncAt           *time.Time  `json:"last_sync_at"`
	LastSyncStatus       string      `gorm:"size:32" json:"last_sync_status"`
	LastError            string      `gorm:"type:text" json:"last_error"`
	CreatedBy            *uuid.UUID  `gorm:"type:uuid" json:"created_by"`
}

func (IntegrationConnection) TableName() string {
	return "integration_connections"
}

// IntegrationSyncJob records an execution of syncing resources from a connected integration.
type IntegrationSyncJob struct {
	BaseModel
	OrganizationID uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	ConnectionID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"connection_id"`
	Resource       string     `gorm:"size:64;not null" json:"resource"`
	Status         string     `gorm:"size:32;not null" json:"status"` // running, completed, failed
	ItemsSynced    int        `gorm:"default:0" json:"items_synced"`
	ErrorMessage   string     `gorm:"type:text" json:"error_message"`
	StartedAt      time.Time  `json:"started_at"`
	CompletedAt    *time.Time `json:"completed_at"`
}

func (IntegrationSyncJob) TableName() string {
	return "integration_sync_jobs"
}

// IntegrationProduct stores normalized product & inventory records synced from a third-party connector.
type IntegrationProduct struct {
	BaseModel
	OrganizationID uuid.UUID `gorm:"type:uuid;index;not null" json:"organization_id"`
	ConnectionID   uuid.UUID `gorm:"type:uuid;index;not null" json:"connection_id"`
	ConnectorKey   string    `gorm:"size:64;not null" json:"connector_key"`
	ExternalID     string    `gorm:"size:128;index;not null" json:"external_id"`
	SKU            string    `gorm:"size:128" json:"sku"`
	Title          string    `gorm:"size:255;not null" json:"title"`
	Category       string    `gorm:"size:128" json:"category"`
	Price          string    `gorm:"size:32" json:"price"`
	Currency       string    `gorm:"size:8;default:'USD'" json:"currency"`
	InventoryQty   int       `gorm:"default:0" json:"inventory_qty"`
	Status         string    `gorm:"size:32;default:'active'" json:"status"`
	SyncedAt       time.Time `json:"synced_at"`
}

func (IntegrationProduct) TableName() string {
	return "integration_products"
}

// IntegrationOrder stores normalized order records synced from a third-party connector.
type IntegrationOrder struct {
	BaseModel
	OrganizationID    uuid.UUID `gorm:"type:uuid;index;not null" json:"organization_id"`
	ConnectionID      uuid.UUID `gorm:"type:uuid;index;not null" json:"connection_id"`
	ConnectorKey      string    `gorm:"size:64;not null" json:"connector_key"`
	ExternalID        string    `gorm:"size:128;index;not null" json:"external_id"`
	OrderNumber       string    `gorm:"size:64;index" json:"order_number"`
	CustomerName      string    `gorm:"size:160" json:"customer_name"`
	ItemsSummary      string    `gorm:"type:text" json:"items_summary"`
	TotalPrice        string    `gorm:"size:32" json:"total_price"`
	Currency          string    `gorm:"size:8;default:'USD'" json:"currency"`
	FulfillmentStatus string    `gorm:"size:64" json:"fulfillment_status"`
	FinancialStatus   string    `gorm:"size:64" json:"financial_status"`
	TrackingNumber    string    `gorm:"size:128" json:"tracking_number"`
	SyncedAt          time.Time `json:"synced_at"`
}

func (IntegrationOrder) TableName() string {
	return "integration_orders"
}
