package handlers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
)

type chatbotKnowledgeOptions struct {
	Disable         bool
	KnowledgeBaseID []uuid.UUID
	QueryOverride   string
	TopK            int
}

func (a *App) generateAIResponseWithKnowledge(
	settings *models.ChatbotSettings,
	session *models.ChatbotSession,
	userMessage string,
	kbOpts chatbotKnowledgeOptions,
) (string, error) {
	// Always preserve existing AIContext behavior intact.
	aiContext := a.buildAIContext(settings.OrganizationID, session, userMessage)
	kbContext := a.buildChatbotKnowledgeContext(settings.OrganizationID, session, userMessage, kbOpts)

	contextData := aiContext
	if kbContext != "" {
		if contextData != "" {
			contextData = contextData + "\n\n" + kbContext
		} else {
			contextData = kbContext
		}
	}

	switch settings.AI.Provider {
	case models.AIProviderOpenAI:
		return a.generateOpenAIResponse(settings, session, userMessage, contextData)
	case models.AIProviderOpenRouter:
		return a.generateOpenRouterResponse(settings, session, userMessage, contextData)
	case models.AIProviderAnthropic:
		return a.generateAnthropicResponse(settings, session, userMessage, contextData)
	case models.AIProviderGoogle:
		return a.generateGoogleResponse(settings, session, userMessage, contextData)
	default:
		return "", fmt.Errorf("unsupported AI provider: %s", settings.AI.Provider)
	}
}

func (a *App) buildChatbotKnowledgeContext(
	orgID uuid.UUID,
	session *models.ChatbotSession,
	userMessage string,
	opts chatbotKnowledgeOptions,
) string {
	if opts.Disable || orgID == uuid.Nil || a.DB == nil {
		return ""
	}

	query := strings.TrimSpace(opts.QueryOverride)
	if query == "" {
		query = strings.TrimSpace(userMessage)
	}
	if query == "" {
		return ""
	}

	whatsAppAccount := ""
	if session != nil {
		whatsAppAccount = strings.TrimSpace(session.WhatsAppAccount)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	resp, err := knowledge.Retrieve(ctx, a.DB, a.HTTPClient, knowledge.RetrieveRequest{
		OrganizationID:  orgID,
		KnowledgeBaseID: opts.KnowledgeBaseID,
		ModuleKey:       models.KBModuleChatbot,
		WhatsAppAccount: whatsAppAccount,
		Query:           query,
		TopK:            opts.TopK,
	})
	if err != nil {
		a.Log.Warn("Chatbot knowledge base retrieval failed",
			"organization_id", orgID,
			"whatsapp_account", whatsAppAccount,
			"error", err)
		return ""
	}
	if resp == nil || len(resp.Results) == 0 {
		return ""
	}

	a.Log.Info("Chatbot retrieved knowledge evidence",
		"organization_id", orgID,
		"whatsapp_account", whatsAppAccount,
		"mode", resp.Mode,
		"hits", len(resp.Results),
		"selected_source_ids", resp.SelectedSourceIDs,
		"latency_ms", resp.LatencyMs)

	return knowledge.FormatPromptEvidence(resp.Results, knowledge.DefaultPromptContextChars)
}

func parseNodeKBIDs(cfg map[string]any) []uuid.UUID {
	if len(cfg) == 0 {
		return nil
	}
	var out []uuid.UUID
	seen := make(map[uuid.UUID]struct{})
	addID := func(raw string) {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || id == uuid.Nil {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}

	switch raw := cfg["knowledge_base_ids"].(type) {
	case []any:
		for _, item := range raw {
			if s, ok := item.(string); ok {
				addID(s)
			}
		}
	case []string:
		for _, s := range raw {
			addID(s)
		}
	case string:
		for _, part := range strings.Split(raw, ",") {
			addID(part)
		}
	}
	if single, ok := cfg["knowledge_base_id"].(string); ok {
		addID(single)
	}
	return out
}
