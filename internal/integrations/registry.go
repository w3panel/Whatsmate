package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ConnectorField describes a form input required to authenticate a connector.
type ConnectorField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // text, password, url
	Required    bool   `json:"required"`
	Placeholder string `json:"placeholder"`
	Secret      bool   `json:"secret"`
}

// ConnectorDefinition describes a supported third-party integration in the catalogue.
type ConnectorDefinition struct {
	Key                  string           `json:"key"`
	Name                 string           `json:"name"`
	Category             string           `json:"category"` // ecommerce, erp, crm, developer, payments, shipping
	Description          string           `json:"description"`
	AuthType             string           `json:"auth_type"` // api_token, basic_auth, bearer
	Status               string           `json:"status"`    // available, planned
	DefaultAPIVersion    string           `json:"default_api_version,omitempty"`
	DefaultBaseURL       string           `json:"default_base_url,omitempty"`
	Capabilities         []string         `json:"capabilities"`
	RecommendedModules   []string         `json:"recommended_modules"`
	Fields               []ConnectorField `json:"fields"`
}

// Credentials holds decrypted connector credentials in memory only.
type Credentials struct {
	AccessToken    string `json:"access_token,omitempty"`
	ConsumerKey    string `json:"consumer_key,omitempty"`
	ConsumerSecret string `json:"consumer_secret,omitempty"`
	APIKey         string `json:"api_key,omitempty"`
	APISecret      string `json:"api_secret,omitempty"`
	Database       string `json:"database,omitempty"`
	Username       string `json:"username,omitempty"`
	AuthHeader     string `json:"auth_header,omitempty"`
}

// NormalizedProduct represents a vendor-agnostic product + stock record.
type NormalizedProduct struct {
	ExternalID   string
	SKU          string
	Title        string
	Category     string
	Price        string
	Currency     string
	InventoryQty int
	Status       string
}

// NormalizedOrder represents a vendor-agnostic order record.
type NormalizedOrder struct {
	ExternalID        string
	OrderNumber       string
	CustomerName      string
	ItemsSummary      string
	TotalPrice        string
	Currency          string
	FulfillmentStatus string
	FinancialStatus   string
	TrackingNumber    string
}

// TestResult captures provider verification details.
type TestResult struct {
	Connected         bool   `json:"connected"`
	ExternalAccountID string `json:"external_account_id,omitempty"`
	AccountName       string `json:"account_name,omitempty"`
	Message           string `json:"message"`
}

// DefaultCatalogue returns the Integration Hub connector catalogue.
func DefaultCatalogue() []ConnectorDefinition {
	return []ConnectorDefinition{
		{
			Key:                "shopify",
			Name:               "Shopify",
			Category:           "ecommerce",
			Description:        "Sync products, inventory quantities, customers, and orders via the Shopify Admin API.",
			AuthType:           "api_token",
			Status:             "available",
			DefaultAPIVersion:  "2025-01",
			Capabilities:       []string{"products.read", "inventory.read", "customers.read", "orders.read", "orders.create"},
			RecommendedModules: []string{"sales_agent", "chatbot", "order_management", "analytics"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "Shopify store domain", Type: "url", Required: true, Placeholder: "https://your-store.myshopify.com"},
				{Key: "access_token", Label: "Admin API access token", Type: "password", Required: true, Placeholder: "shpat_...", Secret: true},
				{Key: "api_version", Label: "API version", Type: "text", Required: false, Placeholder: "2025-01"},
			},
		},
		{
			Key:                "woocommerce",
			Name:               "WooCommerce",
			Category:           "ecommerce",
			Description:        "Connect WordPress WooCommerce stores for catalog lookup, stock checks, and order tracking.",
			AuthType:           "basic_auth",
			Status:             "available",
			Capabilities:       []string{"products.read", "inventory.read", "customers.read", "orders.read", "orders.create"},
			RecommendedModules: []string{"sales_agent", "chatbot", "order_management"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "Store URL", Type: "url", Required: true, Placeholder: "https://shop.example.com"},
				{Key: "consumer_key", Label: "Consumer key", Type: "text", Required: true, Placeholder: "ck_...", Secret: true},
				{Key: "consumer_secret", Label: "Consumer secret", Type: "password", Required: true, Placeholder: "cs_...", Secret: true},
			},
		},
		{
			Key:                "odoo",
			Name:               "Odoo ERP",
			Category:           "erp",
			Description:        "Connect Odoo inventory, items, sales orders, and invoice status as a source of truth.",
			AuthType:           "api_token",
			Status:             "available",
			Capabilities:       []string{"products.read", "inventory.read", "orders.read", "orders.create"},
			RecommendedModules: []string{"sales_agent", "order_management", "analytics"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "Odoo instance URL", Type: "url", Required: true, Placeholder: "https://mycompany.odoo.com"},
				{Key: "database", Label: "Database name", Type: "text", Required: true, Placeholder: "mycompany-prod"},
				{Key: "username", Label: "Username / email", Type: "text", Required: true, Placeholder: "ops@example.com"},
				{Key: "api_key", Label: "API key", Type: "password", Required: true, Placeholder: "Odoo API key", Secret: true},
			},
		},
		{
			Key:                "erpnext",
			Name:               "ERPNext",
			Category:           "erp",
			Description:        "Sync ERPNext items, warehouse stock balances, and sales orders using token auth.",
			AuthType:           "api_token",
			Status:             "available",
			Capabilities:       []string{"products.read", "inventory.read", "orders.read", "orders.create"},
			RecommendedModules: []string{"sales_agent", "order_management", "analytics"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "ERPNext site URL", Type: "url", Required: true, Placeholder: "https://erp.example.com"},
				{Key: "api_key", Label: "API key", Type: "text", Required: true, Placeholder: "ERPNext API key", Secret: true},
				{Key: "api_secret", Label: "API secret", Type: "password", Required: true, Placeholder: "ERPNext API secret", Secret: true},
			},
		},
		{
			Key:                "hubspot",
			Name:               "HubSpot CRM",
			Category:           "crm",
			Description:        "Sync CRM contacts, companies, and qualified sales deals captured by WhatsMate.",
			AuthType:           "bearer",
			Status:             "available",
			DefaultBaseURL:     "https://api.hubapi.com",
			Capabilities:       []string{"customers.read", "customers.write"},
			RecommendedModules: []string{"sales_agent", "crm", "campaigns"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "HubSpot API URL", Type: "url", Required: false, Placeholder: "https://api.hubapi.com"},
				{Key: "access_token", Label: "Private app access token", Type: "password", Required: true, Placeholder: "pat-na1-...", Secret: true},
			},
		},
		{
			Key:                "custom_rest",
			Name:               "Custom REST API",
			Category:           "developer",
			Description:        "Connect internal or bespoke commerce/ERP REST endpoints with SSRF protection.",
			AuthType:           "bearer",
			Status:             "available",
			Capabilities:       []string{"products.read", "inventory.read", "orders.read", "customers.read"},
			RecommendedModules: []string{"sales_agent", "chatbot", "automation"},
			Fields: []ConnectorField{
				{Key: "base_url", Label: "API base URL", Type: "url", Required: true, Placeholder: "https://api.example.com/v1"},
				{Key: "auth_header", Label: "Auth header name", Type: "text", Required: false, Placeholder: "Authorization"},
				{Key: "access_token", Label: "Bearer token / API key", Type: "password", Required: true, Placeholder: "Bearer ...", Secret: true},
			},
		},
		{
			Key:                "stripe",
			Name:               "Stripe",
			Category:           "payments",
			Description:        "Read payment link and invoice settlement status (roadmap connector).",
			AuthType:           "bearer",
			Status:             "planned",
			Capabilities:       []string{"orders.read"},
			RecommendedModules: []string{"order_management", "sales_agent"},
			Fields:             []ConnectorField{},
		},
	}
}

// FindConnector returns a connector definition by key.
func FindConnector(key string) (ConnectorDefinition, bool) {
	for _, c := range DefaultCatalogue() {
		if c.Key == key {
			return c, true
		}
	}
	return ConnectorDefinition{}, false
}

// NormalizeBaseURL validates and normalizes a store/API URL.
func NormalizeBaseURL(connectorKey, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if def, ok := FindConnector(connectorKey); ok && def.DefaultBaseURL != "" {
			return def.DefaultBaseURL, nil
		}
		return "", errors.New("base_url is required")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", errors.New("URL scheme must be https or http")
	}
	if parsed.Host == "" {
		return "", errors.New("URL must include a hostname")
	}
	if parsed.User != nil {
		return "", errors.New("URL must not contain embedded credentials")
	}
	if connectorKey == "shopify" && parsed.Scheme != "https" {
		return "", errors.New("Shopify store URL must use https")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

// TestConnection performs a live verification request against the external connector.
func TestConnection(ctx context.Context, client *http.Client, connectorKey, baseURL, apiVersion string, creds Credentials) (*TestResult, error) {
	if client == nil {
		return nil, errors.New("http client is not configured")
	}

	switch connectorKey {
	case "shopify":
		if strings.TrimSpace(creds.AccessToken) == "" {
			return nil, errors.New("Shopify Admin API access token is required")
		}
		ver := strings.TrimSpace(apiVersion)
		if ver == "" {
			ver = "2025-01"
		}
		endpoint := fmt.Sprintf("%s/admin/api/%s/shop.json", strings.TrimRight(baseURL, "/"), ver)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Shopify-Access-Token", creds.AccessToken)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("Shopify connection failed: %w", err)
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Shopify returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var payload struct {
			Shop struct {
				ID     int64  `json:"id"`
				Name   string `json:"name"`
				Domain string `json:"myshopify_domain"`
			} `json:"shop"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("invalid Shopify response: %w", err)
		}
		extID := payload.Shop.Domain
		if extID == "" && payload.Shop.ID > 0 {
			extID = strconv.FormatInt(payload.Shop.ID, 10)
		}
		return &TestResult{
			Connected:         true,
			ExternalAccountID: extID,
			AccountName:       payload.Shop.Name,
			Message:           fmt.Sprintf("Connected to Shopify store %q (%s)", payload.Shop.Name, extID),
		}, nil

	case "woocommerce":
		if strings.TrimSpace(creds.ConsumerKey) == "" || strings.TrimSpace(creds.ConsumerSecret) == "" {
			return nil, errors.New("WooCommerce consumer_key and consumer_secret are required")
		}
		endpoint := fmt.Sprintf("%s/wp-json/wc/v3/system_status", strings.TrimRight(baseURL, "/"))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(creds.ConsumerKey, creds.ConsumerSecret)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("WooCommerce connection failed: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("WooCommerce returned HTTP %d", resp.StatusCode)
		}
		return &TestResult{
			Connected:         true,
			ExternalAccountID: baseURL,
			Message:           "Connected to WooCommerce REST API v3",
		}, nil

	case "hubspot":
		if strings.TrimSpace(creds.AccessToken) == "" {
			return nil, errors.New("HubSpot access token is required")
		}
		endpoint := fmt.Sprintf("%s/crm/v3/objects/contacts?limit=1", strings.TrimRight(baseURL, "/"))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+creds.AccessToken)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("HubSpot connection failed: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HubSpot returned HTTP %d", resp.StatusCode)
		}
		return &TestResult{
			Connected:         true,
			ExternalAccountID: "hubspot-crm",
			Message:           "Connected to HubSpot CRM API",
		}, nil

	case "odoo", "erpnext", "custom_rest":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL, nil)
		if err != nil {
			return nil, err
		}
		if creds.AccessToken != "" {
			headerName := strings.TrimSpace(creds.AuthHeader)
			if headerName == "" {
				headerName = "Authorization"
			}
			val := creds.AccessToken
			if strings.EqualFold(headerName, "Authorization") && !strings.Contains(val, " ") {
				val = "Bearer " + val
			}
			req.Header.Set(headerName, val)
		} else if creds.APIKey != "" && creds.APISecret != "" {
			req.Header.Set("Authorization", fmt.Sprintf("token %s:%s", creds.APIKey, creds.APISecret))
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%s connection failed: %w", connectorKey, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 500 || resp.StatusCode == 401 || resp.StatusCode == 403 {
			return nil, fmt.Errorf("%s returned HTTP %d", connectorKey, resp.StatusCode)
		}
		return &TestResult{
			Connected:         true,
			ExternalAccountID: baseURL,
			Message:           fmt.Sprintf("Endpoint reachable (HTTP %d)", resp.StatusCode),
		}, nil

	default:
		return nil, fmt.Errorf("connector %q does not support live connection tests yet", connectorKey)
	}
}

// SyncConnector fetches normalized products and orders for supported e-commerce connectors.
func SyncConnector(ctx context.Context, client *http.Client, connectorKey, baseURL, apiVersion string, creds Credentials) ([]NormalizedProduct, []NormalizedOrder, error) {
	if client == nil {
		return nil, nil, errors.New("http client is not configured")
	}

	switch connectorKey {
	case "shopify":
		return syncShopify(ctx, client, baseURL, apiVersion, creds.AccessToken)
	case "woocommerce":
		return syncWooCommerce(ctx, client, baseURL, creds.ConsumerKey, creds.ConsumerSecret)
	default:
		return nil, nil, fmt.Errorf("sync is currently implemented for Shopify and WooCommerce connectors (got %q)", connectorKey)
	}
}

func syncShopify(ctx context.Context, client *http.Client, baseURL, apiVersion, accessToken string) ([]NormalizedProduct, []NormalizedOrder, error) {
	if strings.TrimSpace(accessToken) == "" {
		return nil, nil, errors.New("Shopify access token is missing")
	}
	ver := strings.TrimSpace(apiVersion)
	if ver == "" {
		ver = "2025-01"
	}
	base := strings.TrimRight(baseURL, "/")

	// 1. Fetch products
	prodReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/admin/api/%s/products.json?limit=50", base, ver), nil)
	if err != nil {
		return nil, nil, err
	}
	prodReq.Header.Set("X-Shopify-Access-Token", accessToken)
	prodReq.Header.Set("Accept", "application/json")

	prodResp, err := client.Do(prodReq)
	if err != nil {
		return nil, nil, fmt.Errorf("Shopify products fetch failed: %w", err)
	}
	defer prodResp.Body.Close()
	prodBody, _ := io.ReadAll(io.LimitReader(prodResp.Body, 4<<20))
	if prodResp.StatusCode < 200 || prodResp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("Shopify products API returned HTTP %d", prodResp.StatusCode)
	}

	var shopProdPayload struct {
		Products []struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			ProductType string `json:"product_type"`
			Status      string `json:"status"`
			Variants    []struct {
				SKU               string `json:"sku"`
				Price             string `json:"price"`
				InventoryQuantity int    `json:"inventory_quantity"`
			} `json:"variants"`
		} `json:"products"`
	}
	if err := json.Unmarshal(prodBody, &shopProdPayload); err != nil {
		return nil, nil, fmt.Errorf("failed parsing Shopify products: %w", err)
	}

	products := make([]NormalizedProduct, 0, len(shopProdPayload.Products))
	for _, p := range shopProdPayload.Products {
		sku := ""
		price := "0.00"
		qty := 0
		if len(p.Variants) > 0 {
			sku = p.Variants[0].SKU
			price = p.Variants[0].Price
			for _, v := range p.Variants {
				qty += v.InventoryQuantity
			}
		}
		if sku == "" {
			sku = fmt.Sprintf("SHOP-%d", p.ID)
		}
		category := p.ProductType
		if category == "" {
			category = "General"
		}
		products = append(products, NormalizedProduct{
			ExternalID:   strconv.FormatInt(p.ID, 10),
			SKU:          sku,
			Title:        p.Title,
			Category:     category,
			Price:        price,
			Currency:     "USD",
			InventoryQty: qty,
			Status:       p.Status,
		})
	}

	// 2. Fetch recent orders
	ordReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/admin/api/%s/orders.json?status=any&limit=50", base, ver), nil)
	if err != nil {
		return products, nil, err
	}
	ordReq.Header.Set("X-Shopify-Access-Token", accessToken)
	ordReq.Header.Set("Accept", "application/json")

	ordResp, err := client.Do(ordReq)
	if err != nil {
		return products, nil, fmt.Errorf("Shopify orders fetch failed: %w", err)
	}
	defer ordResp.Body.Close()
	ordBody, _ := io.ReadAll(io.LimitReader(ordResp.Body, 4<<20))
	if ordResp.StatusCode < 200 || ordResp.StatusCode >= 300 {
		// Return synced products even if read_orders scope is not granted
		return products, nil, nil
	}

	var shopOrdPayload struct {
		Orders []struct {
			ID                int64  `json:"id"`
			Name              string `json:"name"`
			TotalPrice        string `json:"total_price"`
			Currency          string `json:"currency"`
			FinancialStatus   string `json:"financial_status"`
			FulfillmentStatus string `json:"fulfillment_status"`
			Customer          *struct {
				FirstName string `json:"first_name"`
				LastName  string `json:"last_name"`
				Email     string `json:"email"`
			} `json:"customer"`
			LineItems []struct {
				Quantity int    `json:"quantity"`
				Title    string `json:"title"`
			} `json:"line_items"`
			Fulfillments []struct {
				TrackingNumber string `json:"tracking_number"`
			} `json:"fulfillments"`
		} `json:"orders"`
	}
	if err := json.Unmarshal(ordBody, &shopOrdPayload); err != nil {
		return products, nil, nil
	}

	orders := make([]NormalizedOrder, 0, len(shopOrdPayload.Orders))
	for _, o := range shopOrdPayload.Orders {
		customer := "Guest customer"
		if o.Customer != nil {
			full := strings.TrimSpace(o.Customer.FirstName + " " + o.Customer.LastName)
			if full != "" {
				customer = full
			} else if o.Customer.Email != "" {
				customer = o.Customer.Email
			}
		}
		var itemParts []string
		for _, li := range o.LineItems {
			itemParts = append(itemParts, fmt.Sprintf("%dx %s", li.Quantity, li.Title))
		}
		tracking := ""
		if len(o.Fulfillments) > 0 {
			tracking = o.Fulfillments[0].TrackingNumber
		}
		fulfillment := o.FulfillmentStatus
		if fulfillment == "" {
			fulfillment = "unfulfilled"
		}
		orders = append(orders, NormalizedOrder{
			ExternalID:        strconv.FormatInt(o.ID, 10),
			OrderNumber:       strings.TrimPrefix(o.Name, "#"),
			CustomerName:      customer,
			ItemsSummary:      strings.Join(itemParts, ", "),
			TotalPrice:        o.TotalPrice,
			Currency:          o.Currency,
			FulfillmentStatus: fulfillment,
			FinancialStatus:   o.FinancialStatus,
			TrackingNumber:    tracking,
		})
	}

	return products, orders, nil
}

func syncWooCommerce(ctx context.Context, client *http.Client, baseURL, key, secret string) ([]NormalizedProduct, []NormalizedOrder, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(secret) == "" {
		return nil, nil, errors.New("WooCommerce consumer key/secret missing")
	}
	base := strings.TrimRight(baseURL, "/")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/wp-json/wc/v3/products?per_page=50", base), nil)
	if err != nil {
		return nil, nil, err
	}
	req.SetBasicAuth(key, secret)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("WooCommerce products fetch failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("WooCommerce products API returned HTTP %d", resp.StatusCode)
	}

	var wooProds []struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		SKU           string `json:"sku"`
		Price         string `json:"price"`
		StockQuantity *int   `json:"stock_quantity"`
		Status        string `json:"status"`
		Categories    []struct {
			Name string `json:"name"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(body, &wooProds); err != nil {
		return nil, nil, fmt.Errorf("failed parsing WooCommerce products: %w", err)
	}

	products := make([]NormalizedProduct, 0, len(wooProds))
	for _, p := range wooProds {
		qty := 0
		if p.StockQuantity != nil {
			qty = *p.StockQuantity
		}
		cat := "General"
		if len(p.Categories) > 0 {
			cat = p.Categories[0].Name
		}
		sku := p.SKU
		if sku == "" {
			sku = fmt.Sprintf("WOO-%d", p.ID)
		}
		products = append(products, NormalizedProduct{
			ExternalID:   strconv.FormatInt(p.ID, 10),
			SKU:          sku,
			Title:        p.Name,
			Category:     cat,
			Price:        p.Price,
			Currency:     "USD",
			InventoryQty: qty,
			Status:       p.Status,
		})
	}
	_ = time.Now()
	return products, nil, nil
}
