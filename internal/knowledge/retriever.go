package knowledge

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"gorm.io/gorm"
)

// RetrieveRequest describes a tenant-scoped Knowledge Base search query.
type RetrieveRequest struct {
	OrganizationID  uuid.UUID
	KnowledgeBaseID []uuid.UUID
	ModuleKey       string
	AgentID         string
	WhatsAppAccount string
	Query           string
	TopK            int
	MinScore        float64
	SourceTypes     []string
	// SkipGrantCheck is reserved for admin test-search endpoints that have
	// already verified RBAC knowledge_bases:read on the organization.
	SkipGrantCheck bool
	// AllowPaused permits admin test-search on paused Knowledge Bases.
	AllowPaused bool
	// EmbedderOverride lets tests inject deterministic query embeddings.
	EmbedderOverride EmbeddingProvider
}

// RetrieveResponse contains ranked snippets and retrieval observability metadata.
type RetrieveResponse struct {
	Results           []SearchCandidate `json:"results"`
	Mode              string            `json:"mode"` // hybrid, fts_only
	LatencyMs         int64             `json:"latency_ms"`
	EmbeddingProvider string            `json:"embedding_provider,omitempty"`
	EmbeddingModel    string            `json:"embedding_model,omitempty"`
	SelectedSourceIDs []string          `json:"selected_source_ids"`
}

// Retrieve enforces tenant + module/agent authorization, runs vector and FTS
// searches per compatible embedding space, and returns merged RRF results.
func Retrieve(ctx context.Context, db *gorm.DB, httpClient *http.Client, req RetrieveRequest) (*RetrieveResponse, error) {
	started := time.Now()

	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	if req.OrganizationID == uuid.Nil {
		return nil, fmt.Errorf("organization_id is required")
	}

	topK := req.TopK
	if topK <= 0 {
		topK = models.DefaultKBTopK
	}
	if topK > models.MaxKBTopK {
		topK = models.MaxKBTopK
	}

	authorizedKBs, err := resolveAuthorizedKBs(ctx, db, req)
	if err != nil {
		return nil, err
	}
	if len(authorizedKBs) == 0 {
		return &RetrieveResponse{
			Results:           []SearchCandidate{},
			Mode:              models.KBEmbeddingProviderFTSOnly,
			LatencyMs:         time.Since(started).Milliseconds(),
			SelectedSourceIDs: []string{},
		}, nil
	}

	kbIDs := make([]uuid.UUID, len(authorizedKBs))
	for i, kb := range authorizedKBs {
		kbIDs[i] = kb.ID
	}

	candidateLimit := topK * 4
	if candidateLimit < 20 {
		candidateLimit = 20
	}

	filter := searchFilter{
		OrgID:       req.OrganizationID,
		KBIDs:       kbIDs,
		SourceTypes: req.SourceTypes,
		AllowPaused: req.AllowPaused,
		Limit:       candidateLimit,
	}

	ftsHits, err := keywordSearch(ctx, db, filter, query)
	if err != nil {
		return nil, fmt.Errorf("keyword search: %w", err)
	}

	var vecHits []SearchCandidate
	mode := models.KBEmbeddingProviderFTSOnly
	usedProvider := ""
	usedModel := ""

	// Group KBs by compatible (provider, model, dim) so we never compare across
	// incompatible vector spaces.
	type embedGroup struct {
		kb  models.KnowledgeBase
		ids []uuid.UUID
	}
	groups := make(map[string]*embedGroup)
	for _, kb := range authorizedKBs {
		if kb.EmbeddingDim <= 0 || kb.EmbeddingProvider == models.KBEmbeddingProviderFTSOnly {
			continue
		}
		key := fmt.Sprintf("%s|%s|%d", kb.EmbeddingProvider, kb.EmbeddingModel, kb.EmbeddingDim)
		g, ok := groups[key]
		if !ok {
			g = &embedGroup{kb: kb}
			groups[key] = g
		}
		g.ids = append(g.ids, kb.ID)
	}

	for _, g := range groups {
		embedder := req.EmbedderOverride
		if embedder == nil {
			embedder, err = ResolveOrgEmbedder(db, httpClient, req.OrganizationID, &g.kb)
			if err != nil || embedder == nil {
				continue
			}
		}
		if embedder.Dimension() != g.kb.EmbeddingDim {
			continue
		}
		vecs, embedErr := embedder.Embed(ctx, []string{query})
		if embedErr != nil || len(vecs) == 0 {
			continue
		}
		groupFilter := filter
		groupFilter.KBIDs = g.ids
		hits, vecErr := vectorSearch(ctx, db, groupFilter, vecs[0], embedder.Dimension())
		if vecErr != nil {
			continue
		}
		vecHits = append(vecHits, hits...)
		mode = "hybrid"
		usedProvider = embedder.Provider()
		usedModel = embedder.Model()
	}

	ranked := rankHybridCandidates(vecHits, ftsHits, topK, req.MinScore)

	sourceSet := make(map[string]struct{})
	sourceIDs := make([]string, 0)
	for _, r := range ranked {
		sid := r.SourceID.String()
		if _, ok := sourceSet[sid]; !ok {
			sourceSet[sid] = struct{}{}
			sourceIDs = append(sourceIDs, sid)
		}
	}

	return &RetrieveResponse{
		Results:           ranked,
		Mode:              mode,
		LatencyMs:         time.Since(started).Milliseconds(),
		EmbeddingProvider: usedProvider,
		EmbeddingModel:    usedModel,
		SelectedSourceIDs: sourceIDs,
	}, nil
}

func resolveAuthorizedKBs(ctx context.Context, db *gorm.DB, req RetrieveRequest) ([]models.KnowledgeBase, error) {
	statuses := []string{models.KBStatusActive}
	if req.AllowPaused {
		statuses = append(statuses, models.KBStatusPaused)
	}

	q := db.WithContext(ctx).Model(&models.KnowledgeBase{}).
		Where("knowledge_bases.organization_id = ? AND knowledge_bases.status IN ? AND knowledge_bases.deleted_at IS NULL", req.OrganizationID, statuses)

	if len(req.KnowledgeBaseID) > 0 {
		q = q.Where("knowledge_bases.id IN ?", req.KnowledgeBaseID)
	}

	if !req.SkipGrantCheck {
		moduleKey := strings.TrimSpace(req.ModuleKey)
		if moduleKey == "" {
			return nil, fmt.Errorf("module_key is required when grant check is enabled")
		}
		agentID := strings.TrimSpace(req.AgentID)
		waAccount := strings.TrimSpace(req.WhatsAppAccount)

		q = q.Joins(`
			JOIN knowledge_base_grants kbg
			  ON kbg.knowledge_base_id = knowledge_bases.id
			 AND kbg.organization_id = knowledge_bases.organization_id
			 AND kbg.deleted_at IS NULL
			 AND kbg.enabled = true
			 AND kbg.module_key = ?
			 AND (kbg.agent_id = '' OR kbg.agent_id = ?)
			 AND (kbg.whats_app_account = '' OR kbg.whats_app_account = ?)
		`, moduleKey, agentID, waAccount).
			Distinct("knowledge_bases.*")
	}

	var kbs []models.KnowledgeBase
	if err := q.Find(&kbs).Error; err != nil {
		return nil, fmt.Errorf("load authorized knowledge bases: %w", err)
	}
	return kbs, nil
}
