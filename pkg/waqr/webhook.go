package waqr

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// ParseWebhookPayload normalizes an incoming webhook body from WAHA, Evolution API,
// or a generic WhatsApp Web bridge into one or more IncomingEvents.
func ParseWebhookPayload(body []byte) ([]IncomingEvent, error) {
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("invalid webhook JSON: %w", err)
	}

	eventName, _ := envelope["event"].(string)
	// Evolution API v2 puts "instance" at the top level; WAHA puts "session"; generic puts "session".
	if _, hasInstance := envelope["instance"]; hasInstance {
		return parseEvolutionWebhook(eventName, envelope)
	}
	if _, hasPayload := envelope["payload"]; hasPayload {
		return parseWAHAWebhook(eventName, envelope)
	}
	return parseGenericWebhook(eventName, envelope)
}

func parseWAHAWebhook(eventName string, env map[string]any) ([]IncomingEvent, error) {
	session, _ := env["session"].(string)
	payload, _ := env["payload"].(map[string]any)
	me, _ := env["me"].(map[string]any)

	switch eventName {
	case "session.status":
		statusStr, _ := payload["status"].(string)
		ev := IncomingEvent{
			Kind:     EventSessionStatus,
			Provider: ProviderWAHA,
			Session:  session,
			Status:   mapWAHAStatus(statusStr),
		}
		if me != nil {
			if id, _ := me["id"].(string); id != "" {
				ev.PhoneNumber = ExtractPhoneFromJID(id)
			}
			if push, _ := me["pushName"].(string); push != "" {
				ev.DisplayName = push
			}
		}
		return []IncomingEvent{ev}, nil

	case "message", "message.any":
		if payload == nil {
			return nil, nil
		}
		from, _ := payload["from"].(string)
		to, _ := payload["to"].(string)
		fromMe, _ := payload["fromMe"].(bool)
		// Skip group, newsletter/channel, and status broadcast traffic.
		if isIgnoredJID(from) || (fromMe && isIgnoredJID(to)) {
			return nil, nil
		}
		id, _ := payload["id"].(string)
		bodyText, _ := payload["body"].(string)
		replyTo, _ := payload["replyTo"].(string)
		if replyTo == "" {
			if quoted, ok := payload["quotedMsgId"].(string); ok {
				replyTo = quoted
			}
		}

		if dataMap, ok := payload["_data"].(map[string]any); ok {
			if alt := extractAltPhoneJID(dataMap); alt != "" {
				if !fromMe && strings.HasSuffix(from, "@lid") {
					from = alt
				} else if fromMe && strings.HasSuffix(to, "@lid") {
					to = alt
				}
			}
		}

		ev := IncomingEvent{
			Kind:        EventMessage,
			Provider:    ProviderWAHA,
			Session:     session,
			MessageID:   id,
			From:        ExtractPhoneFromJID(from),
			To:          ExtractPhoneFromJID(to),
			FromMe:      fromMe,
			MessageType: "text",
			Text:        bodyText,
			ReplyToID:   replyTo,
		}
		if notify, _ := payload["notifyName"].(string); notify != "" {
			ev.ProfileName = notify
		}
		if dataMap, ok := payload["_data"].(map[string]any); ok {
			if pushName, _ := dataMap["notifyName"].(string); pushName != "" && ev.ProfileName == "" {
				ev.ProfileName = pushName
			}
		}
		if hasMedia, _ := payload["hasMedia"].(bool); hasMedia {
			if mediaMap, ok := payload["media"].(map[string]any); ok {
				ev.MediaURL, _ = mediaMap["url"].(string)
				ev.MediaMimeType, _ = mediaMap["mimetype"].(string)
				ev.MediaFilename, _ = mediaMap["filename"].(string)
				ev.MessageType = mediaMimeToMessageType(ev.MediaMimeType)
			}
		}
		if locMap, ok := payload["location"].(map[string]any); ok {
			ev.MessageType = "location"
			ev.Latitude, _ = locMap["latitude"].(float64)
			ev.Longitude, _ = locMap["longitude"].(float64)
			ev.LocName, _ = locMap["description"].(string)
		}
		return []IncomingEvent{ev}, nil

	case "message.ack":
		if payload == nil {
			return nil, nil
		}
		msgID, _ := payload["id"].(string)
		ackName, _ := payload["ackName"].(string)
		ackNum, hasNum := payload["ack"].(float64)
		status := mapWAHAAck(ackName, int(ackNum), hasNum)
		if msgID == "" || status == "" {
			return nil, nil
		}
		return []IncomingEvent{{
			Kind:      EventMessageAck,
			Provider:  ProviderWAHA,
			Session:   session,
			MessageID: msgID,
			AckStatus: status,
		}}, nil

	case "message.reaction":
		if payload == nil {
			return nil, nil
		}
		from, _ := payload["from"].(string)
		if isIgnoredJID(from) {
			return nil, nil
		}
		reaction, _ := payload["reaction"].(map[string]any)
		if reaction == nil {
			return nil, nil
		}
		emoji, _ := reaction["text"].(string)
		targetID, _ := reaction["messageId"].(string)
		return []IncomingEvent{{
			Kind:             EventReaction,
			Provider:         ProviderWAHA,
			Session:          session,
			From:             ExtractPhoneFromJID(from),
			ReactionTargetID: targetID,
			ReactionEmoji:    emoji,
		}}, nil
	}
	return nil, nil
}

func parseEvolutionWebhook(eventName string, env map[string]any) ([]IncomingEvent, error) {
	session, _ := env["instance"].(string)
	data, _ := env["data"].(map[string]any)
	normEvent := strings.ToLower(strings.ReplaceAll(eventName, "_", "."))

	switch normEvent {
	case "qrcode.updated":
		qrMap, _ := data["qrcode"].(map[string]any)
		if qrMap == nil {
			qrMap = data
		}
		code, _ := qrMap["code"].(string)
		b64, _ := qrMap["base64"].(string)
		return []IncomingEvent{{
			Kind:     EventQRUpdated,
			Provider: ProviderEvolution,
			Session:  session,
			Status:   StatusScanQR,
			QRCode:   code,
			QRImage:  normalizeQRImage(b64),
		}}, nil

	case "connection.update":
		state, _ := data["state"].(string)
		ev := IncomingEvent{
			Kind:     EventSessionStatus,
			Provider: ProviderEvolution,
			Session:  session,
			Status:   mapEvolutionStatus(state),
		}
		if wuid, _ := data["wuid"].(string); wuid != "" {
			ev.PhoneNumber = ExtractPhoneFromJID(wuid)
		}
		return []IncomingEvent{ev}, nil

	case "messages.upsert":
		if data == nil {
			return nil, nil
		}
		key, _ := data["key"].(map[string]any)
		if key == nil {
			return nil, nil
		}
		remoteJID, _ := key["remoteJid"].(string)
		if strings.HasSuffix(remoteJID, "@g.us") || remoteJID == "status@broadcast" {
			return nil, nil
		}
		fromMe, _ := key["fromMe"].(bool)
		msgID, _ := key["id"].(string)
		pushName, _ := data["pushName"].(string)

		ev := IncomingEvent{
			Kind:        EventMessage,
			Provider:    ProviderEvolution,
			Session:     session,
			MessageID:   msgID,
			From:        ExtractPhoneFromJID(remoteJID),
			FromMe:      fromMe,
			ProfileName: pushName,
			MessageType: "text",
		}

		msgMap, _ := data["message"].(map[string]any)
		if msgMap != nil {
			if conv, _ := msgMap["conversation"].(string); conv != "" {
				ev.Text = conv
			} else if ext, ok := msgMap["extendedTextMessage"].(map[string]any); ok {
				ev.Text, _ = ext["text"].(string)
			} else if img, ok := msgMap["imageMessage"].(map[string]any); ok {
				ev.MessageType = "image"
				ev.Text, _ = img["caption"].(string)
				ev.MediaMimeType, _ = img["mimetype"].(string)
			} else if vid, ok := msgMap["videoMessage"].(map[string]any); ok {
				ev.MessageType = "video"
				ev.Text, _ = vid["caption"].(string)
				ev.MediaMimeType, _ = vid["mimetype"].(string)
			} else if aud, ok := msgMap["audioMessage"].(map[string]any); ok {
				ev.MessageType = "audio"
				ev.MediaMimeType, _ = aud["mimetype"].(string)
			} else if doc, ok := msgMap["documentMessage"].(map[string]any); ok {
				ev.MessageType = "document"
				ev.Text, _ = doc["caption"].(string)
				ev.MediaMimeType, _ = doc["mimetype"].(string)
				ev.MediaFilename, _ = doc["fileName"].(string)
			} else if react, ok := msgMap["reactionMessage"].(map[string]any); ok {
				ev.Kind = EventReaction
				ev.ReactionEmoji, _ = react["text"].(string)
				if rk, ok := react["key"].(map[string]any); ok {
					ev.ReactionTargetID, _ = rk["id"].(string)
				}
			}
			if b64, _ := msgMap["base64"].(string); b64 != "" {
				if decoded, err := decodeBase64Payload(b64); err == nil {
					ev.MediaData = decoded
				}
			}
		}
		if b64, _ := data["base64"].(string); b64 != "" && len(ev.MediaData) == 0 {
			if decoded, err := decodeBase64Payload(b64); err == nil {
				ev.MediaData = decoded
			}
		}
		return []IncomingEvent{ev}, nil

	case "messages.update":
		if data == nil {
			return nil, nil
		}
		key, _ := data["key"].(map[string]any)
		if key == nil {
			return nil, nil
		}
		msgID, _ := key["id"].(string)
		statusStr, _ := data["status"].(string)
		ack := mapEvolutionAck(statusStr)
		if msgID == "" || ack == "" {
			return nil, nil
		}
		return []IncomingEvent{{
			Kind:      EventMessageAck,
			Provider:  ProviderEvolution,
			Session:   session,
			MessageID: msgID,
			AckStatus: ack,
		}}, nil
	}
	return nil, nil
}

func parseGenericWebhook(eventName string, env map[string]any) ([]IncomingEvent, error) {
	session, _ := env["session"].(string)
	switch eventName {
	case "qr", "qr_updated":
		qr, _ := env["qr"].(string)
		if qr == "" {
			qr, _ = env["qr_code"].(string)
		}
		img, _ := env["qr_image"].(string)
		if img == "" {
			img, _ = env["qr_base64"].(string)
		}
		return []IncomingEvent{{
			Kind:     EventQRUpdated,
			Provider: ProviderGeneric,
			Session:  session,
			Status:   StatusScanQR,
			QRCode:   qr,
			QRImage:  normalizeQRImage(img),
		}}, nil

	case "session.status", "status":
		status, _ := env["status"].(string)
		phone, _ := env["phone_number"].(string)
		name, _ := env["display_name"].(string)
		return []IncomingEvent{{
			Kind:        EventSessionStatus,
			Provider:    ProviderGeneric,
			Session:     session,
			Status:      normalizeGenericStatus(status),
			PhoneNumber: ExtractPhoneFromJID(phone),
			DisplayName: name,
		}}, nil

	case "message":
		from, _ := env["from"].(string)
		to, _ := env["to"].(string)
		fromMe, _ := env["from_me"].(bool)
		msgID, _ := env["message_id"].(string)
		msgType, _ := env["type"].(string)
		if msgType == "" {
			msgType = "text"
		}
		text, _ := env["text"].(string)
		profile, _ := env["profile_name"].(string)
		replyTo, _ := env["reply_to"].(string)
		mediaURL, _ := env["media_url"].(string)
		mediaMime, _ := env["media_mime_type"].(string)
		mediaFile, _ := env["media_filename"].(string)
		var mediaBytes []byte
		if b64, _ := env["media_data"].(string); b64 != "" {
			mediaBytes, _ = decodeBase64Payload(b64)
		}
		return []IncomingEvent{{
			Kind:          EventMessage,
			Provider:      ProviderGeneric,
			Session:       session,
			MessageID:     msgID,
			From:          ExtractPhoneFromJID(from),
			To:            ExtractPhoneFromJID(to),
			FromMe:        fromMe,
			ProfileName:   profile,
			MessageType:   msgType,
			Text:          text,
			ReplyToID:     replyTo,
			MediaURL:      mediaURL,
			MediaData:     mediaBytes,
			MediaMimeType: mediaMime,
			MediaFilename: mediaFile,
		}}, nil

	case "message.status":
		msgID, _ := env["message_id"].(string)
		status, _ := env["status"].(string)
		errText, _ := env["error"].(string)
		return []IncomingEvent{{
			Kind:      EventMessageAck,
			Provider:  ProviderGeneric,
			Session:   session,
			MessageID: msgID,
			AckStatus: strings.ToLower(status),
			AckError:  errText,
		}}, nil

	case "message.reaction":
		from, _ := env["from"].(string)
		targetID, _ := env["message_id"].(string)
		emoji, _ := env["emoji"].(string)
		return []IncomingEvent{{
			Kind:             EventReaction,
			Provider:         ProviderGeneric,
			Session:          session,
			From:             ExtractPhoneFromJID(from),
			ReactionTargetID: targetID,
			ReactionEmoji:    emoji,
		}}, nil
	}
	return nil, nil
}

func decodeBase64Payload(raw string) ([]byte, error) {
	if idx := strings.Index(raw, ","); idx != -1 && strings.HasPrefix(raw, "data:") {
		raw = raw[idx+1:]
	}
	return base64.StdEncoding.DecodeString(raw)
}

func mediaMimeToMessageType(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/webp"):
		return "sticker"
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	default:
		return "document"
	}
}

func mapWAHAAck(ackName string, ackNum int, hasNum bool) string {
	switch strings.ToUpper(strings.TrimSpace(ackName)) {
	case "ERROR":
		return "failed"
	case "SERVER":
		return "sent"
	case "DEVICE":
		return "delivered"
	case "READ", "PLAYED":
		return "read"
	}
	if hasNum {
		switch ackNum {
		case -1:
			return "failed"
		case 1:
			return "sent"
		case 2:
			return "delivered"
		case 3, 4:
			return "read"
		}
	}
	return ""
}

func mapEvolutionAck(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SERVER_ACK", "SENT":
		return "sent"
	case "DELIVERY_ACK", "DELIVERED":
		return "delivered"
	case "READ", "PLAYED":
		return "read"
	case "ERROR", "FAILED":
		return "failed"
	default:
		return ""
	}
}

func isIgnoredJID(jid string) bool {
	return jid == "status@broadcast" ||
		strings.HasSuffix(jid, "@g.us") ||
		strings.HasSuffix(jid, "@newsletter")
}

func extractAltPhoneJID(data map[string]any) string {
	// GOWS / Baileys payloads often include the phone JID in Info.SenderAlt or key.remoteJidAlt.
	if info, ok := data["Info"].(map[string]any); ok {
		if alt, _ := info["SenderAlt"].(string); isPhoneJID(alt) {
			return alt
		}
	}
	if key, ok := data["key"].(map[string]any); ok {
		if alt, _ := key["remoteJidAlt"].(string); isPhoneJID(alt) {
			return alt
		}
	}
	return ""
}

func isPhoneJID(jid string) bool {
	return strings.HasSuffix(jid, "@c.us") || strings.HasSuffix(jid, "@s.whatsapp.net")
}
