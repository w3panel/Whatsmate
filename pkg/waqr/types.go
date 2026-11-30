package waqr

import "net/http"

// Supported QR WhatsApp Web gateway providers.
const (
	ProviderWAHA      = "waha"
	ProviderEvolution = "evolution"
	ProviderGeneric   = "generic"
)

// Normalized session states mapped across providers.
const (
	StatusStarting     = "starting"
	StatusScanQR       = "scan_qr"
	StatusConnected    = "connected"
	StatusDisconnected = "disconnected"
	StatusFailed       = "failed"
)

// GatewayConfig holds connection details for talking to a QR gateway instance.
type GatewayConfig struct {
	Provider      string
	BaseURL       string
	APIKey        string
	WebhookSecret string
	HTTPClient    *http.Client // Optional override (e.g., safehttp client for user-supplied URLs)
}

// SessionInfo describes the current connection and QR state of a gateway session.
type SessionInfo struct {
	Session     string `json:"session"`
	Status      string `json:"status"`
	QRCode      string `json:"qr_code,omitempty"`
	QRImage     string `json:"qr_image,omitempty"`
	PhoneNumber string `json:"phone_number,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

// SendMediaRequest holds parameters for sending media over a QR gateway session.
type SendMediaRequest struct {
	To        string
	MediaType string // image, video, audio, document
	Data      []byte
	MimeType  string
	Filename  string
	Caption   string
	ReplyToID string
}

// Normalized webhook event kinds.
const (
	EventSessionStatus = "session_status"
	EventQRUpdated     = "qr_updated"
	EventMessage       = "message"
	EventMessageAck    = "message_ack"
	EventReaction      = "reaction"
)

// IncomingEvent is the normalized representation of a gateway webhook payload.
type IncomingEvent struct {
	Kind        string
	Provider    string
	Session     string
	Status      string
	QRCode      string
	QRImage     string
	PhoneNumber string
	DisplayName string

	// Message / reaction / ack fields
	MessageID   string
	From        string
	To          string
	FromMe      bool
	ProfileName string
	Timestamp   int64
	MessageType string // text, image, video, audio, document, sticker, location, reaction
	Text        string
	ReplyToID   string

	// Media fields (inline base64 or gateway download URL)
	MediaURL      string
	MediaData     []byte
	MediaMimeType string
	MediaFilename string

	// Location fields
	Latitude  float64
	Longitude float64
	LocName   string
	Address   string

	// Reaction fields
	ReactionTargetID string
	ReactionEmoji    string

	// Status ack fields (sent, delivered, read, failed)
	AckStatus string
	AckError  string
}
