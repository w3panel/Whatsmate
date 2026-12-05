package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func seedIndexedKBForChatbot(
	t *testing.T,
	app *App,
	orgID uuid.UUID,
	kbName, sourceTitle, heading, content string,
	moduleKey, whatsAppAccount string,
) uuid.UUID {
	t.Helper()

	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    orgID,
		Name:              kbName,
		Status:            models.KBStatusActive,
		EmbeddingProvider: models.KBEmbeddingProviderFTSOnly,
		ChunkSize:         models.DefaultKBChunkSize,
		ChunkOverlap:      models.DefaultKBChunkOverlap,
		TopK:              models.DefaultKBTopK,
	}
	require.NoError(t, app.DB.Create(&kb).Error)

	now := time.Now()
	src := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		KnowledgeBaseID: kb.ID,
		Title:           sourceTitle,
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusIndexed,
		ActiveVersion:   1,
		LastIndexedAt:   &now,
	}
	require.NoError(t, app.DB.Create(&src).Error)

	doc := models.KnowledgeDocument{
		BaseModel:        models.BaseModel{ID: uuid.New()},
		OrganizationID:   orgID,
		KnowledgeBaseID:  kb.ID,
		SourceID:         src.ID,
		Title:            sourceTitle,
		Version:          1,
		IsActive:         true,
		ExtractionStatus: models.KBDocStatusIndexed,
		ChunkCount:       1,
	}
	require.NoError(t, app.DB.Create(&doc).Error)

	chunk := models.KnowledgeChunk{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    orgID,
		KnowledgeBaseID:   kb.ID,
		SourceID:          src.ID,
		DocumentID:        doc.ID,
		Version:           1,
		ChunkIndex:        0,
		Heading:           heading,
		Content:           content,
		TokenCount:        len(strings.Fields(content)),
		EmbeddingProvider: models.KBEmbeddingProviderFTSOnly,
	}
	require.NoError(t, app.DB.Create(&chunk).Error)

	if moduleKey != "" {
		grant := models.KnowledgeBaseGrant{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  orgID,
			KnowledgeBaseID: kb.ID,
			ModuleKey:       moduleKey,
			WhatsAppAccount: whatsAppAccount,
			Permission:      models.KBGrantQuery,
			Enabled:         true,
		}
		require.NoError(t, app.DB.Create(&grant).Error)
	}

	return kb.ID
}

func mockOpenAICaptureClient(capturedPrompts *[]string, replyText string) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			var payload struct {
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			_ = json.Unmarshal(raw, &payload)
			for _, m := range payload.Messages {
				if m.Role == "system" {
					*capturedPrompts = append(*capturedPrompts, m.Content)
				}
			}

			respBody, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{
					{"message": map[string]string{"content": replyText}},
				},
			})
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(respBody)),
			}, nil
		}),
	}
}

func TestGenerateAIResponse_PreservesAIContextAndEnforcesKBGrants(t *testing.T) {
	app, org, account, contact, session := newGraphTestFixtures(t)

	// Configure legacy static AIContext entry (must remain untouched).
	aiCtx := models.AIContext{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		WhatsAppAccount: account.Name,
		Name:            "Store Hours",
		ContextType:     models.ContextTypeStatic,
		StaticContent:   "Open Monday through Friday 9am-6pm.",
		Priority:        10,
		IsEnabled:       true,
	}
	require.NoError(t, app.DB.Create(&aiCtx).Error)

	settings := &models.ChatbotSettings{
		OrganizationID:  org.ID,
		WhatsAppAccount: account.Name,
		IsEnabled:       true,
		AI: models.AIConfig{
			Enabled:      true,
			Provider:     models.AIProviderOpenAI,
			APIKey:       "test-openai-key",
			Model:        "gpt-4o-mini",
			MaxTokens:    200,
			SystemPrompt: "You are a helpful store assistant.",
		},
	}

	var prompts []string
	app.HTTPClient = mockOpenAICaptureClient(&prompts, "Here are our return details.")

	t.Run("no Knowledge Base assigned preserves exact AIContext prompt", func(t *testing.T) {
		prompts = nil
		reply, err := app.generateAIResponse(settings, session, "What is your return policy?")
		require.NoError(t, err)
		assert.Equal(t, "Here are our return details.", reply)
		require.Len(t, prompts, 1)
		assert.Contains(t, prompts[0], "You are a helpful store assistant.")
		assert.Contains(t, prompts[0], "## Context Information")
		assert.Contains(t, prompts[0], "Open Monday through Friday 9am-6pm.")
		assert.NotContains(t, prompts[0], "## Knowledge Base Evidence")
	})

	// Seed authorized KB + unauthorized KBs (wrong module, wrong account, other org).
	seedIndexedKBForChatbot(t, app, org.ID, "Authorized Chatbot KB", "Return Policy Doc", "Returns",
		"Customers can return unused warranty items within 30 days with receipt.", models.KBModuleChatbot, account.Name)
	seedIndexedKBForChatbot(t, app, org.ID, "Sales Only KB", "Wholesale Secret", "Margins",
		"Wholesale margin is 45 percent secret warranty pricing.", models.KBModuleSalesAgent, account.Name)
	seedIndexedKBForChatbot(t, app, org.ID, "Other Account KB", "Other Line Doc", "Line B",
		"Other account warranty secret 999 days.", models.KBModuleChatbot, "other-whatsapp-line")

	otherOrg := testutil.CreateTestOrganization(t, app.DB)
	seedIndexedKBForChatbot(t, app, otherOrg.ID, "Tenant 2 KB", "Tenant 2 Secret", "Returns",
		"Cross-tenant warranty data must never leak.", models.KBModuleChatbot, "")

	t.Run("combines AIContext and authorized KB evidence with tenant + grant isolation", func(t *testing.T) {
		prompts = nil
		_ = contact // fixture contact retained for session validity
		reply, err := app.generateAIResponse(settings, session, "What is the warranty return policy?")
		require.NoError(t, err)
		assert.Equal(t, "Here are our return details.", reply)
		require.Len(t, prompts, 1)

		sysPrompt := prompts[0]
		assert.Contains(t, sysPrompt, "## Context Information")
		assert.Contains(t, sysPrompt, "Open Monday through Friday 9am-6pm.")
		assert.Contains(t, sysPrompt, "## Knowledge Base Evidence")
		assert.Contains(t, sysPrompt, "Customers can return unused warranty items within 30 days with receipt.")
		assert.NotContains(t, sysPrompt, "Wholesale margin is 45 percent")
		assert.NotContains(t, sysPrompt, "Other account warranty secret")
		assert.NotContains(t, sysPrompt, "Cross-tenant warranty data")
	})

	t.Run("routes OpenRouter provider to openrouter.ai with KB evidence, token floor, and reasoning retry", func(t *testing.T) {
		var seenURL string
		var seenAuth string
		var seenReferer string
		var seenTitle string
		var seenModel string
		var seenMaxTokens []int
		var openRouterPrompts []string
		attempts := 0

		app.HTTPClient = &http.Client{
			Timeout: 5 * time.Second,
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				attempts++
				seenURL = req.URL.String()
				seenAuth = req.Header.Get("Authorization")
				seenReferer = req.Header.Get("HTTP-Referer")
				seenTitle = req.Header.Get("X-Title")
				raw, _ := io.ReadAll(req.Body)
				var payload struct {
					Model     string `json:"model"`
					MaxTokens int    `json:"max_tokens"`
					Messages  []struct {
						Role    string `json:"role"`
						Content string `json:"content"`
					} `json:"messages"`
				}
				_ = json.Unmarshal(raw, &payload)
				seenModel = payload.Model
				seenMaxTokens = append(seenMaxTokens, payload.MaxTokens)
				for _, m := range payload.Messages {
					if m.Role == "system" {
						openRouterPrompts = append(openRouterPrompts, m.Content)
					}
				}
				if attempts == 1 {
					// Simulate free reasoning model spending max_tokens on thinking.
					respBody, _ := json.Marshal(map[string]any{
						"model": "nvidia/nemotron-3.5-lightning:free",
						"choices": []map[string]any{
							{
								"finish_reason": "length",
								"message": map[string]string{
									"content":   "",
									"reasoning": "Analyzing user query...",
								},
							},
						},
					})
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader(respBody)),
					}, nil
				}
				respBody, _ := json.Marshal(map[string]any{
					"model": "google/gemma-4-26b-a4b-it:free",
					"choices": []map[string]any{
						{"finish_reason": "stop", "message": map[string]string{"content": "OpenRouter KB reply."}},
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(respBody)),
				}, nil
			}),
		}

		orSettings := &models.ChatbotSettings{
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			IsEnabled:       true,
			AI: models.AIConfig{
				Enabled:   true,
				Provider:  models.AIProviderOpenRouter,
				APIKey:    "sk-or-v1-test-key",
				Model:     "",
				MaxTokens: 500,
			},
		}
		reply, err := app.generateAIResponse(orSettings, session, "What is the warranty return policy?")
		require.NoError(t, err)
		assert.Equal(t, "OpenRouter KB reply.", reply)
		assert.Equal(t, 2, attempts)
		assert.Equal(t, []int{2048, 4096}, seenMaxTokens)
		assert.Equal(t, "https://openrouter.ai/api/v1/chat/completions", seenURL)
		assert.Equal(t, "Bearer sk-or-v1-test-key", seenAuth)
		assert.Equal(t, "https://whatsmate.io", seenReferer)
		assert.Equal(t, "WhatsMate", seenTitle)
		assert.Equal(t, "openrouter/free", seenModel)
		require.Len(t, openRouterPrompts, 2)
		assert.Contains(t, openRouterPrompts[1], "Customers can return unused warranty items within 30 days with receipt.")
	})
}

func TestExecChatAIResponse_FlowNodeKnowledgeBaseOptions(t *testing.T) {
	app, org, account, contact, session := newGraphTestFixtures(t)
	createChatbotSettings(t, app, org.ID, account.Name, models.AIConfig{
		Enabled:      true,
		Provider:     models.AIProviderOpenAI,
		APIKey:       "test-openai-key",
		Model:        "gpt-4o-mini",
		MaxTokens:    200,
		SystemPrompt: "Flow assistant.",
	})

	kb1ID := seedIndexedKBForChatbot(t, app, org.ID, "Shipping KB", "Shipping FAQ", "Express",
		"Express shipping delivers orders over $50 free within 2 days.", models.KBModuleChatbot, account.Name)
	seedIndexedKBForChatbot(t, app, org.ID, "Billing KB", "Billing FAQ", "Invoices",
		"Billing invoices can be downloaded anytime; shipping charges may vary.", models.KBModuleChatbot, account.Name)

	var prompts []string
	app.HTTPClient = mockOpenAICaptureClient(&prompts, "Express shipping takes 2 days.")

	t.Run("scopes flow ai_response node to configured knowledge_base_ids using customer input", func(t *testing.T) {
		prompts = nil
		session.CurrentStep = "ai"
		session.SessionData = models.JSONB{}
		session.Status = models.SessionStatusActive
		require.NoError(t, app.DB.Save(session).Error)

		flow := &models.ChatbotFlow{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "kb-scoped-ai-flow",
			IsEnabled:       true,
			Graph: models.JSONB{
				"version":    2,
				"entry_node": "ai",
				"nodes": []any{
					map[string]any{
						"id":    "ai",
						"type":  "ai_response",
						"label": "ask",
						"config": map[string]any{
							"prompt_template":    "Answer briefly as support.",
							"knowledge_base_ids": []string{kb1ID.String()},
						},
					},
					map[string]any{"id": "end", "type": "end"},
				},
				"edges": []any{
					map[string]any{"from": "ai", "to": "end", "condition": "default"},
				},
			},
		}
		require.NoError(t, app.DB.Create(flow).Error)

		require.NoError(t, app.runChatGraph(account, contact, session, flow, "How fast is express shipping?", "", nil))
		require.NoError(t, app.DB.First(session, session.ID).Error)
		assert.Equal(t, models.SessionStatusCompleted, session.Status)
		require.Len(t, prompts, 1)
		assert.Contains(t, prompts[0], "Express shipping delivers orders over $50 free within 2 days.")
		assert.NotContains(t, prompts[0], "Billing invoices can be downloaded")
	})

	t.Run("disables KB retrieval when use_knowledge_base is false", func(t *testing.T) {
		prompts = nil
		session.CurrentStep = "ai"
		session.SessionData = models.JSONB{}
		session.Status = models.SessionStatusActive
		require.NoError(t, app.DB.Save(session).Error)

		flow := &models.ChatbotFlow{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "kb-disabled-ai-flow",
			IsEnabled:       true,
			Graph: models.JSONB{
				"version":    2,
				"entry_node": "ai",
				"nodes": []any{
					map[string]any{
						"id":    "ai",
						"type":  "ai_response",
						"label": "ask",
						"config": map[string]any{
							"use_knowledge_base": false,
						},
					},
					map[string]any{"id": "end", "type": "end"},
				},
				"edges": []any{
					map[string]any{"from": "ai", "to": "end", "condition": "default"},
				},
			},
		}
		require.NoError(t, app.DB.Create(flow).Error)

		require.NoError(t, app.runChatGraph(account, contact, session, flow, "How fast is express shipping?", "", nil))
		require.Len(t, prompts, 1)
		assert.NotContains(t, prompts[0], "## Knowledge Base Evidence")
	})
}
