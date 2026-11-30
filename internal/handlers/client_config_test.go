package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func TestGetEmbeddedSignupConfig(t *testing.T) {
	t.Parallel()

	// Setup test app using the DB/Redis fixture
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	// Configure global fallback values
	app.Config.WhatsApp.AppID = "test-app-id-123"
	app.Config.WhatsApp.ConfigID = "test-config-id-456"
	app.Config.WhatsApp.APIVersion = "v21.0"

	// Create test request with valid auth context
	req := testutil.NewGETRequest(t)
	testutil.SetAuthContext(req, org.ID, user.ID)

	// Call handler
	err := app.GetEmbeddedSignupConfig(req)
	require.NoError(t, err)
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	// Parse response body
	var resp struct {
		Data struct {
			WhatsAppAppID      string `json:"whatsapp_app_id"`
			WhatsAppConfigID   string `json:"whatsapp_config_id"`
			WhatsAppAPIVersion string `json:"whatsapp_api_version"`
		} `json:"data"`
	}
	err = json.Unmarshal(testutil.GetResponseBody(req), &resp)
	require.NoError(t, err)
	assert.Equal(t, "test-app-id-123", resp.Data.WhatsAppAppID)
	assert.Equal(t, "test-config-id-456", resp.Data.WhatsAppConfigID)
	assert.Equal(t, "v21.0", resp.Data.WhatsAppAPIVersion)
}

func TestGetEmbeddedSignupConfig_EmptyValues(t *testing.T) {
	t.Parallel()

	// Setup test app using the DB/Redis fixture
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	// Configure global fallback values to empty
	app.Config.WhatsApp.AppID = ""
	app.Config.WhatsApp.ConfigID = ""
	app.Config.WhatsApp.APIVersion = "v21.0"

	// Create test request with valid auth context
	req := testutil.NewGETRequest(t)
	testutil.SetAuthContext(req, org.ID, user.ID)

	// Call handler
	err := app.GetEmbeddedSignupConfig(req)
	require.NoError(t, err)
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	body := string(testutil.GetResponseBody(req))
	// Verify that empty fields are omitted from JSON due to omitempty
	assert.False(t, strings.Contains(body, "whatsapp_app_id"))
	assert.False(t, strings.Contains(body, "whatsapp_config_id"))

	// Parse response body - should still default to empty strings in the struct
	var resp struct {
		Data struct {
			WhatsAppAppID      string `json:"whatsapp_app_id"`
			WhatsAppConfigID   string `json:"whatsapp_config_id"`
			WhatsAppAPIVersion string `json:"whatsapp_api_version"`
		} `json:"data"`
	}
	err = json.Unmarshal([]byte(body), &resp)
	require.NoError(t, err)
	assert.Equal(t, "", resp.Data.WhatsAppAppID)
	assert.Equal(t, "", resp.Data.WhatsAppConfigID)
}

func TestGetBranding(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	app.Config.App.Name = "Acme Chat"
	app.Config.App.Tagline = "Support Suite"
	app.Config.App.LogoURL = "https://acme.example.com/logo.png"
	app.Config.App.FaviconURL = "https://acme.example.com/fav.svg"
	app.Config.App.PrimaryColor = "#128c7e"
	app.Config.App.PrimaryDarkColor = "#25d366"
	app.Config.App.WebsiteURL = "https://acme.example.com/"
	app.Config.App.HidePoweredBy = true

	req := testutil.NewGETRequest(t)
	err := app.GetBranding(req)
	require.NoError(t, err)
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var resp struct {
		Data struct {
			Name             string `json:"name"`
			Tagline          string `json:"tagline"`
			LogoURL          string `json:"logo_url"`
			FaviconURL       string `json:"favicon_url"`
			PrimaryColor     string `json:"primary_color"`
			PrimaryDarkColor string `json:"primary_dark_color"`
			WebsiteURL       string `json:"website_url"`
			HidePoweredBy    bool   `json:"hide_powered_by"`
		} `json:"data"`
	}
	err = json.Unmarshal(testutil.GetResponseBody(req), &resp)
	require.NoError(t, err)
	assert.Equal(t, "Acme Chat", resp.Data.Name)
	assert.Equal(t, "Support Suite", resp.Data.Tagline)
	assert.Equal(t, "https://acme.example.com/logo.png", resp.Data.LogoURL)
	assert.Equal(t, "https://acme.example.com/fav.svg", resp.Data.FaviconURL)
	assert.Equal(t, "#128c7e", resp.Data.PrimaryColor)
	assert.Equal(t, "#25d366", resp.Data.PrimaryDarkColor)
	assert.Equal(t, "https://acme.example.com/", resp.Data.WebsiteURL)
	assert.True(t, resp.Data.HidePoweredBy)
}
