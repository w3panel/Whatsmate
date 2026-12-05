package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/handlers"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/pkg/waqr"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/logf"
)

type fakeQRGateway struct {
	mu       sync.Mutex
	status   string
	qrCode   string
	phone    string
	name     string
	sentText []string
	failInit bool
	server   *httptest.Server
}

func newFakeQRGateway(t *testing.T) *fakeQRGateway {
	t.Helper()
	f := &fakeQRGateway{
		status: "SCAN_QR_CODE",
		qrCode: "2@fake-qr-payload",
		phone:  "919800011223",
		name:   "QR Test Business",
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			if f.failInit {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"gateway unavailable"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"status":"` + f.status + `"}`))
		case r.Method == http.MethodGet && len(r.URL.Path) > len("/api/sessions/") && r.URL.Path[:14] == "/api/sessions/":
			if f.status == "WORKING" {
				_, _ = w.Write([]byte(`{"status":"WORKING","me":{"id":"` + f.phone + `@c.us","pushName":"` + f.name + `"}}`))
			} else {
				_, _ = w.Write([]byte(`{"status":"` + f.status + `"}`))
			}
		case r.Method == http.MethodGet && r.URL.Query().Get("format") == "image":
			_, _ = w.Write([]byte(`{"mimetype":"image/png","data":"iVBORw0KGgo="}`))
		case r.Method == http.MethodGet && r.URL.Query().Get("format") == "raw":
			_, _ = w.Write([]byte(`{"value":"` + f.qrCode + `"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/sendText":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if txt, ok := body["text"].(string); ok {
				f.sentText = append(f.sentText, txt)
			}
			_, _ = w.Write([]byte(`{"id":"qr-sent-1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/reaction":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.Method == http.MethodPost && len(r.URL.Path) > 5 && r.URL.Path[len(r.URL.Path)-5:] == "/stop":
			f.status = "STOPPED"
			_, _ = w.Write([]byte(`{"status":"STOPPED"}`))
		case r.Method == http.MethodPost && len(r.URL.Path) > 7 && r.URL.Path[len(r.URL.Path)-7:] == "/logout":
			f.status = "SCAN_QR_CODE"
			_, _ = w.Write([]byte(`{"status":"SCAN_QR_CODE"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func newAppWithQRGateway(t *testing.T, gw *fakeQRGateway) *handlers.App {
	t.Helper()
	app := newTestApp(t)
	app.QRClient = waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	app.Config.QRGateway = config.QRGatewayConfig{
		Enabled:       true,
		Provider:      waqr.ProviderWAHA,
		BaseURL:       gw.server.URL,
		APIKey:        "test-gw-key",
		WebhookSecret: "qr-hook-secret",
	}
	return app
}

func TestApp_QRGatewayConfig_And_Lifecycle(t *testing.T) {
	t.Parallel()

	gw := newFakeQRGateway(t)
	app := newAppWithQRGateway(t, gw)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	// 1. Config check
	cfgReq := testutil.NewGETRequest(t)
	testutil.SetAuthContext(cfgReq, org.ID, user.ID)
	require.NoError(t, app.GetQRGatewayConfig(cfgReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(cfgReq))

	var cfgResp struct {
		Enabled           bool   `json:"enabled"`
		DefaultProvider   string `json:"default_provider"`
		HasDefaultGateway bool   `json:"has_default_gateway"`
	}
	testutil.ParseEnvelopeResponse(t, cfgReq, &cfgResp)
	assert.True(t, cfgResp.Enabled)
	assert.Equal(t, waqr.ProviderWAHA, cfgResp.DefaultProvider)
	assert.True(t, cfgResp.HasDefaultGateway)

	// 2. Create QR account & obtain initial QR code
	createReq := testutil.NewJSONRequest(t, map[string]any{
		"name":                "Support QR",
		"provider":            "waha",
		"is_default_outgoing": true,
	})
	testutil.SetAuthContext(createReq, org.ID, user.ID)
	require.NoError(t, app.CreateQRAccount(createReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(createReq))

	var created struct {
		Account handlers.AccountResponse `json:"account"`
		Session waqr.SessionInfo         `json:"session"`
	}
	testutil.ParseEnvelopeResponse(t, createReq, &created)
	assert.Equal(t, models.ConnectionTypeQR, created.Account.ConnectionType)
	assert.Equal(t, "pending_qr", created.Account.Status)
	assert.Equal(t, "2@fake-qr-payload", created.Session.QRCode)
	assert.NotEmpty(t, created.Account.GatewaySession)

	// 3. Simulate phone scanning QR -> gateway status flips to WORKING
	gw.mu.Lock()
	gw.status = "WORKING"
	gw.mu.Unlock()

	getQRReq := testutil.NewGETRequest(t)
	testutil.SetAuthContext(getQRReq, org.ID, user.ID)
	testutil.SetPathParam(getQRReq, "id", created.Account.ID.String())
	require.NoError(t, app.GetQRCode(getQRReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(getQRReq))

	var refreshed struct {
		Account handlers.AccountResponse `json:"account"`
		Session waqr.SessionInfo         `json:"session"`
	}
	testutil.ParseEnvelopeResponse(t, getQRReq, &refreshed)
	assert.Equal(t, "active", refreshed.Account.Status)
	assert.Equal(t, "919800011223", refreshed.Account.PhoneNumber)
	assert.Equal(t, "QR Test Business", refreshed.Account.DisplayName)

	// 4. Test connection endpoint works for QR account
	testReq := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(testReq, org.ID, user.ID)
	testutil.SetPathParam(testReq, "id", created.Account.ID.String())
	require.NoError(t, app.TestAccountConnection(testReq))
	var testResp map[string]any
	testutil.ParseEnvelopeResponse(t, testReq, &testResp)
	assert.Equal(t, true, testResp["success"])

	// 5. Disconnect & Logout
	discReq := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(discReq, org.ID, user.ID)
	testutil.SetPathParam(discReq, "id", created.Account.ID.String())
	require.NoError(t, app.DisconnectQRSession(discReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(discReq))

	logoutReq := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(logoutReq, org.ID, user.ID)
	testutil.SetPathParam(logoutReq, "id", created.Account.ID.String())
	require.NoError(t, app.LogoutQRSession(logoutReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(logoutReq))
}

func TestApp_CreateQRAccount_RollsBackOnGatewayFailure(t *testing.T) {
	t.Parallel()

	gw := newFakeQRGateway(t)
	gw.failInit = true
	app := newAppWithQRGateway(t, gw)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	req := testutil.NewJSONRequest(t, map[string]any{"name": "Broken QR"})
	testutil.SetAuthContext(req, org.ID, user.ID)
	require.NoError(t, app.CreateQRAccount(req))
	assert.Equal(t, fasthttp.StatusBadGateway, testutil.GetResponseStatusCode(req))

	var count int64
	app.DB.Unscoped().Model(&models.WhatsAppAccount{}).Where("organization_id = ?", org.ID).Count(&count)
	assert.Equal(t, int64(0), count)
}

func TestApp_QRWebhookHandler_And_OutgoingSend(t *testing.T) {
	t.Parallel()

	gw := newFakeQRGateway(t)
	app := newAppWithQRGateway(t, gw)
	org := testutil.CreateTestOrganization(t, app.DB)

	acc := &models.WhatsAppAccount{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: org.ID,
		Name:           "qr-line",
		PhoneID:        "wm_session_hook",
		BusinessID:     "qr",
		ConnectionType: models.ConnectionTypeQR,
		QRProvider:     waqr.ProviderWAHA,
		GatewaySession: "wm_session_hook",
		Status:         "active",
	}
	require.NoError(t, app.DB.Create(acc).Error)

	// Invalid secret is rejected
	badReq := testutil.NewJSONRequest(t, map[string]any{"event": "message"})
	testutil.SetHeader(badReq, "X-QR-Webhook-Secret", "wrong")
	require.NoError(t, app.QRWebhookHandler(badReq))
	assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(badReq))

	// Valid incoming message creates contact & message
	hookReq := testutil.NewJSONRequest(t, map[string]any{
		"event":   "message",
		"session": "wm_session_hook",
		"payload": map[string]any{
			"id":         "qr-in-1",
			"from":       "919111222333@c.us",
			"to":         "919800011223@c.us",
			"fromMe":     false,
			"body":       "Need help",
			"notifyName": "Bob",
		},
	})
	testutil.SetHeader(hookReq, "X-QR-Webhook-Secret", "qr-hook-secret")
	require.NoError(t, app.QRWebhookHandler(hookReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(hookReq))

	var contact models.Contact
	require.NoError(t, app.DB.Where("organization_id = ? AND phone_number = ?", org.ID, "919111222333").First(&contact).Error)
	assert.Equal(t, "Bob", contact.ProfileName)
	assert.Equal(t, "qr-line", contact.WhatsAppAccount)

	var inMsg models.Message
	require.NoError(t, app.DB.Where("whats_app_message_id = ?", "qr-in-1").First(&inMsg).Error)
	assert.Equal(t, "Need help", inMsg.Content)

	// Send outgoing reply synchronously via SendOutgoingMessage
	outMsg, err := app.SendOutgoingMessage(context.Background(), handlers.OutgoingMessageRequest{
		Account: acc,
		Contact: &contact,
		Type:    models.MessageTypeText,
		Content: "Hello Bob!",
	}, handlers.MessageSendOptions{Async: false})
	require.NoError(t, err)
	assert.NotNil(t, outMsg)

	var persisted models.Message
	require.NoError(t, app.DB.First(&persisted, "id = ?", outMsg.ID).Error)
	assert.Equal(t, models.MessageStatusSent, persisted.Status)
	assert.Equal(t, "qr-sent-1", persisted.WhatsAppMessageID)

	gw.mu.Lock()
	assert.Equal(t, []string{"Hello Bob!"}, gw.sentText)
	gw.mu.Unlock()
}

func TestApp_CreateQRAccount_WAHACoreDefaultSessionFallback(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			name, _ := body["name"].(string)
			if name != "default" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"statusCode":422,"message":"WAHA Core support only 'default' session"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"name":"default","status":"SCAN_QR_CODE"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/sessions/default":
			_, _ = w.Write([]byte(`{"name":"default","status":"SCAN_QR_CODE"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/default/auth/qr" && r.URL.Query().Get("format") == "image":
			_, _ = w.Write([]byte(`{"mimetype":"image/png","data":"iVBORw0KGgo="}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/default/auth/qr" && r.URL.Query().Get("format") == "raw":
			_, _ = w.Write([]byte(`{"value":"2@core-qr"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	app := newTestApp(t)
	app.QRClient = waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	app.Config.QRGateway = config.QRGatewayConfig{
		Enabled:  true,
		Provider: waqr.ProviderWAHA,
		BaseURL:  srv.URL,
	}

	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	firstReq := testutil.NewJSONRequest(t, map[string]any{"name": "Primary Core QR"})
	testutil.SetAuthContext(firstReq, org.ID, user.ID)
	require.NoError(t, app.CreateQRAccount(firstReq))
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(firstReq))

	var firstResp struct {
		Account handlers.AccountResponse `json:"account"`
		Session waqr.SessionInfo         `json:"session"`
	}
	testutil.ParseEnvelopeResponse(t, firstReq, &firstResp)
	assert.Equal(t, "default", firstResp.Account.GatewaySession)
	assert.Equal(t, "2@core-qr", firstResp.Session.QRCode)

	// A second account on the same WAHA Core server should fail cleanly with 409 and roll back.
	secondReq := testutil.NewJSONRequest(t, map[string]any{"name": "Second Core QR"})
	testutil.SetAuthContext(secondReq, org.ID, user.ID)
	require.NoError(t, app.CreateQRAccount(secondReq))
	assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(secondReq))

	var count int64
	app.DB.Unscoped().Model(&models.WhatsAppAccount{}).Where("organization_id = ?", org.ID).Count(&count)
	assert.Equal(t, int64(1), count)
}
