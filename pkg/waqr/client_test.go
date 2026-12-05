package waqr_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shridarpatil/whatomate/pkg/waqr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zerodha/logf"
)

func TestExtractPhoneFromJID(t *testing.T) {
	assert.Equal(t, "919876543210", waqr.ExtractPhoneFromJID("919876543210:1@s.whatsapp.net"))
	assert.Equal(t, "919876543210", waqr.ExtractPhoneFromJID("919876543210@c.us"))
	assert.Equal(t, "919876543210", waqr.ExtractPhoneFromJID("+919876543210"))
	assert.Equal(t, "1203630000000@g.us", waqr.ExtractPhoneFromJID("1203630000000@g.us"))
	assert.Equal(t, "273319253307610@lid", waqr.ExtractPhoneFromJID("273319253307610@lid"))
}

func TestClient_WAHA_NoLIDFallbackRetry(t *testing.T) {
	var attempts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/sendText":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			chatID, _ := body["chatId"].(string)
			attempts = append(attempts, chatID)
			if chatID == "273319253307610@c.us" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"statusCode":500,"exception":{"message":"No LID for user"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"retry-ok-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/sess1/lids/273319253307610@lid":
			_, _ = w.Write([]byte(`{"lid":"273319253307610@lid","pn":"919947381028@c.us"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	cfg := waqr.GatewayConfig{Provider: waqr.ProviderWAHA, BaseURL: srv.URL}

	msgID, err := client.SendText(context.Background(), cfg, "sess1", "273319253307610", "hello how are you", "")
	require.NoError(t, err)
	assert.Equal(t, "retry-ok-1", msgID)
	assert.Equal(t, []string{"273319253307610@c.us", "919947381028@c.us"}, attempts)
}

func TestClient_WAHA_LifecycleAndSend(t *testing.T) {
	var seenAPIKey string
	var sentTextPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAPIKey = r.Header.Get("X-Api-Key")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"name":"sess1","status":"SCAN_QR_CODE"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/sessions/sess1":
			_, _ = w.Write([]byte(`{"name":"sess1","status":"SCAN_QR_CODE"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/sess1/auth/qr" && r.URL.Query().Get("format") == "image":
			_, _ = w.Write([]byte(`{"mimetype":"image/png","data":"iVBORw0KGgo="}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/sess1/auth/qr" && r.URL.Query().Get("format") == "raw":
			_, _ = w.Write([]byte(`{"value":"2@raw-qr-token"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/sendText":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &sentTextPayload)
			_, _ = w.Write([]byte(`{"id":"true_919876543210@c.us_ABC123"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions/sess1/logout":
			_, _ = w.Write([]byte(`{"status":"STOPPED"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	cfg := waqr.GatewayConfig{
		Provider: waqr.ProviderWAHA,
		BaseURL:  srv.URL,
		APIKey:   "secret-key",
	}

	info, err := client.StartSession(context.Background(), cfg, "sess1", "https://example.com/api/qr-webhook")
	require.NoError(t, err)
	assert.Equal(t, "secret-key", seenAPIKey)
	assert.Equal(t, waqr.StatusScanQR, info.Status)
	assert.Equal(t, "data:image/png;base64,iVBORw0KGgo=", info.QRImage)
	assert.Equal(t, "2@raw-qr-token", info.QRCode)

	msgID, err := client.SendText(context.Background(), cfg, "sess1", "+91 98765 43210", "Hello!", "prev-id")
	require.NoError(t, err)
	assert.Equal(t, "true_919876543210@c.us_ABC123", msgID)
	assert.Equal(t, "919876543210@c.us", sentTextPayload["chatId"])
	assert.Equal(t, "Hello!", sentTextPayload["text"])
	assert.Equal(t, "prev-id", sentTextPayload["reply_to"])

	require.NoError(t, client.LogoutSession(context.Background(), cfg, "sess1"))
}

func TestClient_Evolution_SendMediaAndStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "evo-key", r.Header.Get("apikey"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/instance/connectionState/evo1":
			_, _ = w.Write([]byte(`{"instance":{"instanceName":"evo1","state":"open"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/message/sendMedia/evo1":
			_, _ = w.Write([]byte(`{"key":{"id":"EVO_MSG_1"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	cfg := waqr.GatewayConfig{
		Provider: waqr.ProviderEvolution,
		BaseURL:  srv.URL,
		APIKey:   "evo-key",
	}

	status, err := client.GetSessionStatus(context.Background(), cfg, "evo1")
	require.NoError(t, err)
	assert.Equal(t, waqr.StatusConnected, status.Status)

	msgID, err := client.SendMedia(context.Background(), cfg, "evo1", waqr.SendMediaRequest{
		To:        "+15551234567",
		MediaType: "image",
		Data:      []byte("pngbytes"),
		MimeType:  "image/png",
		Filename:  "pic.png",
		Caption:   "Look",
	})
	require.NoError(t, err)
	assert.Equal(t, "EVO_MSG_1", msgID)
}

func TestParseWebhookPayload_WAHA_And_Evolution(t *testing.T) {
	wahaStatus := []byte(`{
		"event": "session.status",
		"session": "wm_123",
		"me": {"id": "919999888877:2@c.us", "pushName": "Support Line"},
		"payload": {"status": "WORKING"}
	}`)
	events, err := waqr.ParseWebhookPayload(wahaStatus)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, waqr.EventSessionStatus, events[0].Kind)
	assert.Equal(t, waqr.StatusConnected, events[0].Status)
	assert.Equal(t, "919999888877", events[0].PhoneNumber)
	assert.Equal(t, "Support Line", events[0].DisplayName)

	wahaMsg := []byte(`{
		"event": "message",
		"session": "wm_123",
		"payload": {
			"id": "waha-msg-1",
			"from": "919876543210@c.us",
			"to": "919999888877@c.us",
			"fromMe": false,
			"body": "Hi there",
			"notifyName": "Alice"
		}
	}`)
	events, err = waqr.ParseWebhookPayload(wahaMsg)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, waqr.EventMessage, events[0].Kind)
	assert.Equal(t, "919876543210", events[0].From)
	assert.Equal(t, "Alice", events[0].ProfileName)
	assert.Equal(t, "Hi there", events[0].Text)

	evoAck := []byte(`{
		"event": "messages.update",
		"instance": "wm_evo",
		"data": {
			"key": {"id": "evo-msg-9"},
			"status": "READ"
		}
	}`)
	events, err = waqr.ParseWebhookPayload(evoAck)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, waqr.EventMessageAck, events[0].Kind)
	assert.Equal(t, "evo-msg-9", events[0].MessageID)
	assert.Equal(t, "read", events[0].AckStatus)
}

func TestClient_WAHA_CoreDefaultSessionFallback(t *testing.T) {
	var createdNames []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			name, _ := body["name"].(string)
			createdNames = append(createdNames, name)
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
	defer srv.Close()

	client := waqr.New(logf.New(logf.Opts{Level: logf.ErrorLevel}))
	cfg := waqr.GatewayConfig{Provider: waqr.ProviderWAHA, BaseURL: srv.URL}

	info, err := client.StartSession(context.Background(), cfg, "wm_custom123", "https://example.com/api/qr-webhook")
	require.NoError(t, err)
	assert.Equal(t, []string{"wm_custom123", "default"}, createdNames)
	assert.Equal(t, "default", info.Session)
	assert.Equal(t, "2@core-qr", info.QRCode)
}
