package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"gorm.io/gorm"
)

const embeddingBatchSize = 64

// EmbeddingProvider generates vector embeddings for text chunks and queries.
type EmbeddingProvider interface {
	Provider() string
	Model() string
	Dimension() int
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// OpenAIEmbedder calls the OpenAI Embeddings API.
type OpenAIEmbedder struct {
	APIKey     string
	ModelName  string
	Dim        int
	BaseURL    string
	HTTPClient *http.Client
}

func (e *OpenAIEmbedder) Provider() string { return models.KBEmbeddingProviderOpenAI }
func (e *OpenAIEmbedder) Model() string    { return e.ModelName }
func (e *OpenAIEmbedder) Dimension() int   { return e.Dim }

// Embed generates embeddings in bounded batches.
func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	baseURL := strings.TrimSuffix(e.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	endpoint := baseURL + "/v1/embeddings"
	client := e.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embeddingBatchSize {
		end := start + embeddingBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[start:end]

		payload, err := json.Marshal(map[string]any{
			"model": e.ModelName,
			"input": batch,
		})
		if err != nil {
			return nil, fmt.Errorf("marshal openai embedding request: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("create openai embedding request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+e.APIKey)

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("openai embedding request failed: %w", err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read openai embedding response: %w", readErr)
		}
		if resp.StatusCode != http.StatusOK {
			var errBody struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			_ = json.Unmarshal(body, &errBody)
			if errBody.Error.Message != "" {
				return nil, fmt.Errorf("openai embeddings error (%d): %s", resp.StatusCode, errBody.Error.Message)
			}
			return nil, fmt.Errorf("openai embeddings returned status %d", resp.StatusCode)
		}

		var parsed struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("parse openai embedding response: %w", err)
		}
		if len(parsed.Data) != len(batch) {
			return nil, fmt.Errorf("openai embedding count mismatch: got %d, want %d", len(parsed.Data), len(batch))
		}

		batchOut := make([][]float32, len(batch))
		for _, item := range parsed.Data {
			if item.Index < 0 || item.Index >= len(batch) {
				return nil, fmt.Errorf("openai embedding index out of range: %d", item.Index)
			}
			if e.Dim > 0 && len(item.Embedding) != e.Dim {
				return nil, fmt.Errorf("openai embedding dimension mismatch: got %d, want %d", len(item.Embedding), e.Dim)
			}
			batchOut[item.Index] = item.Embedding
		}
		out = append(out, batchOut...)
	}
	return out, nil
}

// GoogleEmbedder calls the Google Gemini batchEmbedContents API.
type GoogleEmbedder struct {
	APIKey     string
	ModelName  string
	Dim        int
	BaseURL    string
	HTTPClient *http.Client
}

func (e *GoogleEmbedder) Provider() string { return models.KBEmbeddingProviderGoogle }
func (e *GoogleEmbedder) Model() string    { return e.ModelName }
func (e *GoogleEmbedder) Dimension() int   { return e.Dim }

// Embed generates embeddings via Gemini batchEmbedContents.
func (e *GoogleEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	baseURL := strings.TrimSuffix(e.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:batchEmbedContents?key=%s", baseURL, e.ModelName, e.APIKey)
	client := e.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embeddingBatchSize {
		end := start + embeddingBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[start:end]

		requests := make([]map[string]any, len(batch))
		for i, text := range batch {
			requests[i] = map[string]any{
				"model": "models/" + e.ModelName,
				"content": map[string]any{
					"parts": []map[string]string{{"text": text}},
				},
			}
		}

		payload, err := json.Marshal(map[string]any{"requests": requests})
		if err != nil {
			return nil, fmt.Errorf("marshal google embedding request: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("create google embedding request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("google embedding request failed: %w", err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read google embedding response: %w", readErr)
		}
		if resp.StatusCode != http.StatusOK {
			var errBody struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			_ = json.Unmarshal(body, &errBody)
			if errBody.Error.Message != "" {
				return nil, fmt.Errorf("google embeddings error (%d): %s", resp.StatusCode, errBody.Error.Message)
			}
			return nil, fmt.Errorf("google embeddings returned status %d", resp.StatusCode)
		}

		var parsed struct {
			Embeddings []struct {
				Values []float32 `json:"values"`
			} `json:"embeddings"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("parse google embedding response: %w", err)
		}
		if len(parsed.Embeddings) != len(batch) {
			return nil, fmt.Errorf("google embedding count mismatch: got %d, want %d", len(parsed.Embeddings), len(batch))
		}
		for _, item := range parsed.Embeddings {
			if e.Dim > 0 && len(item.Values) != e.Dim {
				return nil, fmt.Errorf("google embedding dimension mismatch: got %d, want %d", len(item.Values), e.Dim)
			}
			out = append(out, item.Values)
		}
	}
	return out, nil
}

// ResolveOrgEmbedder selects an EmbeddingProvider for kb using the organization's
// ChatbotSettings AI keys. Returns (nil, nil) when the Knowledge Base should be
// indexed with PostgreSQL FTS only (fts_only, or auto without an OpenAI/Google key).
func ResolveOrgEmbedder(db *gorm.DB, httpClient *http.Client, orgID uuid.UUID, kb *models.KnowledgeBase) (EmbeddingProvider, error) {
	if kb.EmbeddingProvider == models.KBEmbeddingProviderFTSOnly {
		return nil, nil
	}

	var settings []models.ChatbotSettings
	if err := db.Where("organization_id = ? AND ai_api_key <> ''", orgID).
		Order("whats_app_account ASC").
		Find(&settings).Error; err != nil {
		return nil, fmt.Errorf("load chatbot AI settings: %w", err)
	}

	findKey := func(provider models.AIProvider) string {
		for _, s := range settings {
			if s.AI.Provider == provider && strings.TrimSpace(s.AI.APIKey) != "" {
				return strings.TrimSpace(s.AI.APIKey)
			}
		}
		return ""
	}

	switch kb.EmbeddingProvider {
	case models.KBEmbeddingProviderOpenAI:
		key := findKey(models.AIProviderOpenAI)
		if key == "" {
			return nil, fmt.Errorf("OpenAI API key is not configured in Chatbot AI settings for embedding_provider=openai")
		}
		_, model, dim, err := models.ResolveEmbeddingSpec(models.KBEmbeddingProviderOpenAI, kb.EmbeddingModel)
		if err != nil {
			return nil, err
		}
		return &OpenAIEmbedder{APIKey: key, ModelName: model, Dim: dim, HTTPClient: httpClient}, nil

	case models.KBEmbeddingProviderGoogle:
		key := findKey(models.AIProviderGoogle)
		if key == "" {
			return nil, fmt.Errorf("Google AI API key is not configured in Chatbot AI settings for embedding_provider=google")
		}
		_, model, dim, err := models.ResolveEmbeddingSpec(models.KBEmbeddingProviderGoogle, kb.EmbeddingModel)
		if err != nil {
			return nil, err
		}
		return &GoogleEmbedder{APIKey: key, ModelName: model, Dim: dim, HTTPClient: httpClient}, nil

	case "", models.KBEmbeddingProviderAuto:
		// If KB already locked to a concrete embedding model/dim, honor that provider first.
		if kb.EmbeddingDim > 0 && kb.EmbeddingModel != "" {
			if _, _, dim, err := models.ResolveEmbeddingSpec(models.KBEmbeddingProviderOpenAI, kb.EmbeddingModel); err == nil && dim == kb.EmbeddingDim {
				if key := findKey(models.AIProviderOpenAI); key != "" {
					return &OpenAIEmbedder{APIKey: key, ModelName: kb.EmbeddingModel, Dim: dim, HTTPClient: httpClient}, nil
				}
				return nil, fmt.Errorf("OpenAI API key required to match existing %s (%d-dim) index", kb.EmbeddingModel, kb.EmbeddingDim)
			}
			if _, _, dim, err := models.ResolveEmbeddingSpec(models.KBEmbeddingProviderGoogle, kb.EmbeddingModel); err == nil && dim == kb.EmbeddingDim {
				if key := findKey(models.AIProviderGoogle); key != "" {
					return &GoogleEmbedder{APIKey: key, ModelName: kb.EmbeddingModel, Dim: dim, HTTPClient: httpClient}, nil
				}
				return nil, fmt.Errorf("Google AI API key required to match existing %s (%d-dim) index", kb.EmbeddingModel, kb.EmbeddingDim)
			}
		}

		if key := findKey(models.AIProviderOpenAI); key != "" {
			return &OpenAIEmbedder{
				APIKey:     key,
				ModelName:  models.DefaultOpenAIEmbeddingModel,
				Dim:        models.DefaultOpenAIEmbeddingDim,
				HTTPClient: httpClient,
			}, nil
		}
		if key := findKey(models.AIProviderGoogle); key != "" {
			return &GoogleEmbedder{
				APIKey:     key,
				ModelName:  models.DefaultGoogleEmbeddingModel,
				Dim:        models.DefaultGoogleEmbeddingDim,
				HTTPClient: httpClient,
			}, nil
		}
		// Graceful FTS-only fallback (e.g. Anthropic-only or unconfigured org).
		return nil, nil

	default:
		return nil, fmt.Errorf("unsupported embedding_provider %q", kb.EmbeddingProvider)
	}
}

// FormatVectorLiteral converts a float32 slice into a pgvector literal string "[0.1,0.2,...]".
func FormatVectorLiteral(vec []float32) string {
	if len(vec) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(vec)*10 + 2)
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(v), 'f', 6, 32))
	}
	b.WriteByte(']')
	return b.String()
}
