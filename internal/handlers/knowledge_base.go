package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/queue"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

// KnowledgeBaseResponse represents a Knowledge Base returned by the API.
type KnowledgeBaseResponse struct {
	ID                string `json:"id"`
	OrganizationID    string `json:"organization_id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	Status            string `json:"status"`
	EmbeddingProvider string `json:"embedding_provider"`
	EmbeddingModel    string `json:"embedding_model"`
	EmbeddingDim      int    `json:"embedding_dim"`
	ChunkSize         int    `json:"chunk_size"`
	ChunkOverlap      int    `json:"chunk_overlap"`
	TopK              int    `json:"top_k"`
	SourcesCount      int64  `json:"sources_count"`
	DocumentsCount    int64  `json:"documents_count"`
	ChunksCount       int64  `json:"chunks_count"`
	CreatedByName     string `json:"created_by_name,omitempty"`
	UpdatedByName     string `json:"updated_by_name,omitempty"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// CreateKnowledgeBaseRequest creates a new Knowledge Base.
type CreateKnowledgeBaseRequest struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	Status            string `json:"status"`
	EmbeddingProvider string `json:"embedding_provider"`
	EmbeddingModel    string `json:"embedding_model"`
	ChunkSize         int    `json:"chunk_size"`
	ChunkOverlap      int    `json:"chunk_overlap"`
	TopK              int    `json:"top_k"`
}

// UpdateKnowledgeBaseRequest updates an existing Knowledge Base.
type UpdateKnowledgeBaseRequest struct {
	Name              *string `json:"name"`
	Description       *string `json:"description"`
	Status            *string `json:"status"`
	EmbeddingProvider *string `json:"embedding_provider"`
	EmbeddingModel    *string `json:"embedding_model"`
	ChunkSize         *int    `json:"chunk_size"`
	ChunkOverlap      *int    `json:"chunk_overlap"`
	TopK              *int    `json:"top_k"`
}

// KnowledgeBaseGrantInput defines one module/agent access grant entry.
type KnowledgeBaseGrantInput struct {
	ModuleKey       string `json:"module_key"`
	AgentID         string `json:"agent_id"`
	WhatsAppAccount string `json:"whatsapp_account"`
	Permission      string `json:"permission"`
	Enabled         *bool  `json:"enabled"`
}

// UpdateKnowledgeBaseAccessRequest replaces module/agent grants for a Knowledge Base.
type UpdateKnowledgeBaseAccessRequest struct {
	Grants []KnowledgeBaseGrantInput `json:"grants"`
}

// CreateKnowledgeTextSourceRequest creates a manual text or FAQ source.
type CreateKnowledgeTextSourceRequest struct {
	Title      string              `json:"title"`
	SourceType string              `json:"source_type"` // text (default) or faq
	Content    string              `json:"content"`
	FAQs       []knowledge.FAQItem `json:"faqs"`
}

// CreateKnowledgeURLSourceRequest submits a public URL for controlled crawling.
type CreateKnowledgeURLSourceRequest struct {
	URL           string `json:"url"`
	Title         string `json:"title"`
	MaxPages      int    `json:"max_pages"`
	MaxDepth      int    `json:"max_depth"`
	RespectRobots *bool  `json:"respect_robots"`
}

// TestSearchKnowledgeBaseRequest executes a hybrid retrieval preview query.
type TestSearchKnowledgeBaseRequest struct {
	Query       string   `json:"query"`
	TopK        int      `json:"top_k"`
	MinScore    float64  `json:"min_score"`
	SourceTypes []string `json:"source_types"`
}

func (a *App) knowledgeFileStore() *knowledge.FileStore {
	var storageCfg *config.StorageConfig
	if a.Config != nil {
		storageCfg = &a.Config.Storage
	}
	return knowledge.NewFileStore(storageCfg, a.S3Client)
}

func (a *App) createAndEnqueueKnowledgeJob(
	ctx context.Context,
	kb *models.KnowledgeBase,
	source *models.KnowledgeSource,
	jobType string,
	targetVersion int,
) (*models.KnowledgeIngestionJob, error) {
	job := &models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  kb.OrganizationID,
		KnowledgeBaseID: kb.ID,
		SourceID:        source.ID,
		JobType:         jobType,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   targetVersion,
		MaxAttempts:     3,
	}
	if err := a.DB.Create(job).Error; err != nil {
		return nil, err
	}

	if a.KnowledgeQueue != nil {
		msg := &queue.KnowledgeIngestJob{
			JobID:           job.ID,
			OrganizationID:  kb.OrganizationID,
			KnowledgeBaseID: kb.ID,
			SourceID:        source.ID,
			JobType:         jobType,
			TargetVersion:   targetVersion,
		}
		if err := a.KnowledgeQueue.EnqueueKnowledgeIngest(ctx, msg); err != nil {
			a.Log.Error("Failed to enqueue knowledge ingestion job", "error", err, "job_id", job.ID)
			_ = a.DB.Model(job).Updates(map[string]any{
				"status":        models.KBJobStatusFailed,
				"error_message": "Failed to enqueue background ingestion job",
			}).Error
			return job, fmt.Errorf("enqueue ingestion job: %w", err)
		}
	}

	return job, nil
}

type kbCountRow struct {
	KnowledgeBaseID uuid.UUID
	Count           int64
}

type sourceCountRow struct {
	SourceID uuid.UUID
	Count    int64
}

func (a *App) loadKBCounts(orgID uuid.UUID, kbIDs []uuid.UUID) (sources, docs, chunks map[uuid.UUID]int64) {
	sources = make(map[uuid.UUID]int64)
	docs = make(map[uuid.UUID]int64)
	chunks = make(map[uuid.UUID]int64)
	if len(kbIDs) == 0 {
		return
	}

	var srcRows, docRows, chunkRows []kbCountRow
	a.DB.Model(&models.KnowledgeSource{}).
		Select("knowledge_base_id, count(*) as count").
		Where("organization_id = ? AND knowledge_base_id IN ?", orgID, kbIDs).
		Group("knowledge_base_id").
		Scan(&srcRows)
	for _, r := range srcRows {
		sources[r.KnowledgeBaseID] = r.Count
	}

	a.DB.Model(&models.KnowledgeDocument{}).
		Select("knowledge_base_id, count(*) as count").
		Where("organization_id = ? AND knowledge_base_id IN ? AND is_active = ?", orgID, kbIDs, true).
		Group("knowledge_base_id").
		Scan(&docRows)
	for _, r := range docRows {
		docs[r.KnowledgeBaseID] = r.Count
	}

	a.DB.Model(&models.KnowledgeChunk{}).
		Select("knowledge_base_id, count(*) as count").
		Where("organization_id = ? AND knowledge_base_id IN ?", orgID, kbIDs).
		Group("knowledge_base_id").
		Scan(&chunkRows)
	for _, r := range chunkRows {
		chunks[r.KnowledgeBaseID] = r.Count
	}
	return
}

func formatKnowledgeBaseResponse(kb models.KnowledgeBase, sourcesCount, docsCount, chunksCount int64) KnowledgeBaseResponse {
	resp := KnowledgeBaseResponse{
		ID:                kb.ID.String(),
		OrganizationID:    kb.OrganizationID.String(),
		Name:              kb.Name,
		Description:       kb.Description,
		Status:            kb.Status,
		EmbeddingProvider: kb.EmbeddingProvider,
		EmbeddingModel:    kb.EmbeddingModel,
		EmbeddingDim:      kb.EmbeddingDim,
		ChunkSize:         kb.ChunkSize,
		ChunkOverlap:      kb.ChunkOverlap,
		TopK:              kb.TopK,
		SourcesCount:      sourcesCount,
		DocumentsCount:    docsCount,
		ChunksCount:       chunksCount,
		CreatedAt:         kb.CreatedAt.Format(time.RFC3339),
		UpdatedAt:         kb.UpdatedAt.Format(time.RFC3339),
	}
	if kb.CreatedBy != nil {
		resp.CreatedByName = kb.CreatedBy.FullName
	}
	if kb.UpdatedBy != nil {
		resp.UpdatedByName = kb.UpdatedBy.FullName
	}
	return resp
}

func (a *App) kbNameExists(orgID uuid.UUID, name string, excludeID *uuid.UUID) (bool, error) {
	q := a.DB.Model(&models.KnowledgeBase{}).
		Where("organization_id = ? AND lower(name) = lower(?)", orgID, name)
	if excludeID != nil {
		q = q.Where("id <> ?", *excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListKnowledgeBases lists all Knowledge Bases for the active organization.
func (a *App) ListKnowledgeBases(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	pg := parsePagination(r)
	search := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("search")))
	status := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("status")))

	query := a.DB.Model(&models.KnowledgeBase{}).Where("organization_id = ?", orgID)
	if search != "" {
		pattern := "%" + search + "%"
		query = query.Where("name ILIKE ? OR description ILIKE ?", pattern, pattern)
	}
	if status != "" {
		if !models.IsValidKBStatus(status) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid status filter", nil, "")
		}
		query = query.Where("status = ?", status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		a.Log.Error("Failed to count knowledge bases", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch knowledge bases", nil, "")
	}

	var kbs []models.KnowledgeBase
	if err := pg.Apply(query.Preload("CreatedBy").Preload("UpdatedBy").Order("created_at DESC")).
		Find(&kbs).Error; err != nil {
		a.Log.Error("Failed to list knowledge bases", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch knowledge bases", nil, "")
	}

	kbIDs := make([]uuid.UUID, len(kbs))
	for i, kb := range kbs {
		kbIDs[i] = kb.ID
	}
	srcCounts, docCounts, chunkCounts := a.loadKBCounts(orgID, kbIDs)

	items := make([]KnowledgeBaseResponse, len(kbs))
	for i, kb := range kbs {
		items[i] = formatKnowledgeBaseResponse(kb, srcCounts[kb.ID], docCounts[kb.ID], chunkCounts[kb.ID])
	}

	return r.SendEnvelope(listEnvelope("knowledge_bases", items, total, pg))
}

// CreateKnowledgeBase creates a new tenant-scoped Knowledge Base.
func (a *App) CreateKnowledgeBase(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	var req CreateKnowledgeBaseRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Name is required", nil, "")
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = models.KBStatusActive
	}
	if !models.IsValidKBStatus(status) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid status; must be active, paused, or archived", nil, "")
	}

	provider, model, dim, err := models.ResolveEmbeddingSpec(req.EmbeddingProvider, req.EmbeddingModel)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	chunkSize := req.ChunkSize
	if chunkSize == 0 {
		chunkSize = models.DefaultKBChunkSize
	}
	chunkOverlap := req.ChunkOverlap
	if chunkOverlap == 0 && req.ChunkSize == 0 {
		chunkOverlap = models.DefaultKBChunkOverlap
	}
	topK := req.TopK
	if topK == 0 {
		topK = models.DefaultKBTopK
	}
	if err := models.ValidateKBChunking(chunkSize, chunkOverlap, topK); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	exists, err := a.kbNameExists(orgID, name, nil)
	if err != nil {
		a.Log.Error("Failed to check knowledge base name", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create knowledge base", nil, "")
	}
	if exists {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "A knowledge base with this name already exists", nil, "")
	}

	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    orgID,
		Name:              name,
		Description:       strings.TrimSpace(req.Description),
		Status:            status,
		EmbeddingProvider: provider,
		EmbeddingModel:    model,
		EmbeddingDim:      dim,
		ChunkSize:         chunkSize,
		ChunkOverlap:      chunkOverlap,
		TopK:              topK,
		CreatedByID:       &userID,
		UpdatedByID:       &userID,
	}

	if err := a.DB.Create(&kb).Error; err != nil {
		a.Log.Error("Failed to create knowledge base", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create knowledge base", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_base", kb.ID, models.AuditActionCreated, nil, &kb)

	return r.SendEnvelope(map[string]any{
		"knowledge_base": formatKnowledgeBaseResponse(kb, 0, 0, 0),
		"message":        "Knowledge base created successfully",
	})
}

// GetKnowledgeBase returns a single Knowledge Base with counts and access grants.
func (a *App) GetKnowledgeBase(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	var kb models.KnowledgeBase
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).
		Preload("CreatedBy").Preload("UpdatedBy").
		First(&kb).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Knowledge base not found", nil, "")
	}

	srcCounts, docCounts, chunkCounts := a.loadKBCounts(orgID, []uuid.UUID{kb.ID})

	var grants []models.KnowledgeBaseGrant
	a.DB.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
		Order("module_key ASC, agent_id ASC").
		Find(&grants)

	return r.SendEnvelope(map[string]any{
		"knowledge_base": formatKnowledgeBaseResponse(kb, srcCounts[kb.ID], docCounts[kb.ID], chunkCounts[kb.ID]),
		"grants":         grants,
	})
}

// UpdateKnowledgeBase updates a Knowledge Base's metadata, chunking, or embedding configuration.
func (a *App) UpdateKnowledgeBase(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, id, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	oldKB := *kb

	var req UpdateKnowledgeBaseRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Name cannot be empty", nil, "")
		}
		exists, err := a.kbNameExists(orgID, name, &kb.ID)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update knowledge base", nil, "")
		}
		if exists {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "A knowledge base with this name already exists", nil, "")
		}
		kb.Name = name
	}

	if req.Description != nil {
		kb.Description = strings.TrimSpace(*req.Description)
	}

	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if !models.IsValidKBStatus(status) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid status; must be active, paused, or archived", nil, "")
		}
		kb.Status = status
	}

	if req.ChunkSize != nil {
		kb.ChunkSize = *req.ChunkSize
	}
	if req.ChunkOverlap != nil {
		kb.ChunkOverlap = *req.ChunkOverlap
	}
	if req.TopK != nil {
		kb.TopK = *req.TopK
	}
	if err := models.ValidateKBChunking(kb.ChunkSize, kb.ChunkOverlap, kb.TopK); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	if req.EmbeddingProvider != nil || req.EmbeddingModel != nil {
		nextProvider := kb.EmbeddingProvider
		if req.EmbeddingProvider != nil {
			nextProvider = *req.EmbeddingProvider
		}
		nextModel := kb.EmbeddingModel
		if req.EmbeddingModel != nil {
			nextModel = *req.EmbeddingModel
		}

		resolvedProvider, resolvedModel, resolvedDim, err := models.ResolveEmbeddingSpec(nextProvider, nextModel)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
		}

		if resolvedProvider != kb.EmbeddingProvider || resolvedModel != kb.EmbeddingModel || resolvedDim != kb.EmbeddingDim {
			var chunkCount int64
			a.DB.Model(&models.KnowledgeChunk{}).
				Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
				Count(&chunkCount)
			if chunkCount > 0 {
				return r.SendErrorEnvelope(
					fasthttp.StatusConflict,
					"Cannot change embedding provider or model while indexed chunks exist; delete or re-index sources first",
					nil,
					"",
				)
			}
			kb.EmbeddingProvider = resolvedProvider
			kb.EmbeddingModel = resolvedModel
			kb.EmbeddingDim = resolvedDim
		}
	}

	kb.UpdatedByID = &userID

	if err := a.DB.Save(kb).Error; err != nil {
		a.Log.Error("Failed to update knowledge base", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update knowledge base", nil, "")
	}

	srcCounts, docCounts, chunkCounts := a.loadKBCounts(orgID, []uuid.UUID{kb.ID})
	a.logAudit(orgID, userID, "knowledge_base", kb.ID, models.AuditActionUpdated, &oldKB, kb)

	return r.SendEnvelope(map[string]any{
		"knowledge_base": formatKnowledgeBaseResponse(*kb, srcCounts[kb.ID], docCounts[kb.ID], chunkCounts[kb.ID]),
		"message":        "Knowledge base updated successfully",
	})
}

// DeleteKnowledgeBase soft-deletes a Knowledge Base and all dependent records in its organization.
func (a *App) DeleteKnowledgeBase(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionDelete)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, id, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	var storageKeys []string
	a.DB.Model(&models.KnowledgeSource{}).
		Where("organization_id = ? AND knowledge_base_id = ? AND storage_key <> ''", orgID, kb.ID).
		Pluck("storage_key", &storageKeys)

	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeIngestionJob{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeChunk{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeDocument{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeBaseGrant{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND knowledge_base_id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeSource{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", orgID, kb.ID).
			Delete(&models.KnowledgeBase{}).Error
	})
	if err != nil {
		a.Log.Error("Failed to delete knowledge base", "error", err, "kb_id", kb.ID)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete knowledge base", nil, "")
	}

	store := a.knowledgeFileStore()
	for _, key := range storageKeys {
		if delErr := store.Delete(context.Background(), key); delErr != nil {
			a.Log.Warn("Failed to delete knowledge source file", "error", delErr, "key", key)
		}
	}

	a.logAudit(orgID, userID, "knowledge_base", kb.ID, models.AuditActionDeleted, kb, nil)

	return r.SendEnvelope(map[string]any{
		"message": "Knowledge base deleted successfully",
	})
}

// GetKnowledgeBaseAccess returns the module/agent access grants for a Knowledge Base.
func (a *App) GetKnowledgeBaseAccess(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	if _, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, id, orgID, "Knowledge base"); err != nil {
		return nil
	}

	var grants []models.KnowledgeBaseGrant
	if err := a.DB.Where("organization_id = ? AND knowledge_base_id = ?", orgID, id).
		Order("module_key ASC, agent_id ASC").
		Find(&grants).Error; err != nil {
		a.Log.Error("Failed to fetch knowledge base access grants", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch access grants", nil, "")
	}

	return r.SendEnvelope(map[string]any{
		"knowledge_base_id": id.String(),
		"grants":            grants,
	})
}

// UpdateKnowledgeBaseAccess replaces the module/agent access grants for a Knowledge Base.
func (a *App) UpdateKnowledgeBaseAccess(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	if _, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, id, orgID, "Knowledge base"); err != nil {
		return nil
	}

	var req UpdateKnowledgeBaseAccessRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	var oldGrants []models.KnowledgeBaseGrant
	a.DB.Where("organization_id = ? AND knowledge_base_id = ?", orgID, id).Find(&oldGrants)

	seen := make(map[string]struct{}, len(req.Grants))
	newGrants := make([]models.KnowledgeBaseGrant, 0, len(req.Grants))
	for _, g := range req.Grants {
		moduleKey := strings.TrimSpace(g.ModuleKey)
		if !models.IsValidKBModuleKey(moduleKey) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, fmt.Sprintf("Unsupported module_key %q", g.ModuleKey), nil, "")
		}
		perm := strings.TrimSpace(g.Permission)
		if perm == "" {
			perm = models.KBGrantQuery
		}
		if !models.IsValidKBGrantPermission(perm) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, fmt.Sprintf("Unsupported grant permission %q", g.Permission), nil, "")
		}
		agentID := strings.TrimSpace(g.AgentID)
		waAccount := strings.TrimSpace(g.WhatsAppAccount)
		dedupKey := moduleKey + "|" + agentID + "|" + waAccount
		if _, dup := seen[dedupKey]; dup {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Duplicate grant target in request", nil, "")
		}
		seen[dedupKey] = struct{}{}

		enabled := true
		if g.Enabled != nil {
			enabled = *g.Enabled
		}

		newGrants = append(newGrants, models.KnowledgeBaseGrant{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  orgID,
			KnowledgeBaseID: id,
			ModuleKey:       moduleKey,
			AgentID:         agentID,
			WhatsAppAccount: waAccount,
			Permission:      perm,
			Enabled:         enabled,
			CreatedByID:     &userID,
		})
	}

	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().
			Where("organization_id = ? AND knowledge_base_id = ?", orgID, id).
			Delete(&models.KnowledgeBaseGrant{}).Error; err != nil {
			return err
		}
		if len(newGrants) > 0 {
			if err := tx.Create(&newGrants).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		a.Log.Error("Failed to update knowledge base access grants", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update access grants", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_base_access", id, models.AuditActionUpdated, oldGrants, newGrants)

	return r.SendEnvelope(map[string]any{
		"knowledge_base_id": id.String(),
		"grants":            newGrants,
		"message":           "Knowledge base access updated successfully",
	})
}

// ListKnowledgeSources lists sources belonging to a Knowledge Base.
func (a *App) ListKnowledgeSources(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	kbID, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	if _, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, kbID, orgID, "Knowledge base"); err != nil {
		return nil
	}

	pg := parsePagination(r)
	search := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("search")))
	status := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("status")))
	sourceType := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("source_type")))

	query := a.DB.Model(&models.KnowledgeSource{}).
		Where("organization_id = ? AND knowledge_base_id = ?", orgID, kbID)
	if search != "" {
		pattern := "%" + search + "%"
		query = query.Where("title ILIKE ? OR file_name ILIKE ? OR source_url ILIKE ?", pattern, pattern, pattern)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if sourceType != "" {
		query = query.Where("source_type = ?", sourceType)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		a.Log.Error("Failed to count knowledge sources", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch knowledge sources", nil, "")
	}

	var sources []models.KnowledgeSource
	if err := pg.Apply(query.Order("created_at DESC")).Find(&sources).Error; err != nil {
		a.Log.Error("Failed to list knowledge sources", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch knowledge sources", nil, "")
	}

	if len(sources) > 0 {
		sourceIDs := make([]uuid.UUID, len(sources))
		for i, s := range sources {
			sourceIDs[i] = s.ID
		}
		var rows []sourceCountRow
		a.DB.Model(&models.KnowledgeChunk{}).
			Select("source_id, count(*) as count").
			Where("organization_id = ? AND source_id IN ?", orgID, sourceIDs).
			Group("source_id").
			Scan(&rows)
		countMap := make(map[uuid.UUID]int64, len(rows))
		for _, row := range rows {
			countMap[row.SourceID] = row.Count
		}
		for i := range sources {
			sources[i].ChunksCount = countMap[sources[i].ID]
		}
	}

	return r.SendEnvelope(listEnvelope("sources", sources, total, pg))
}

// GetKnowledgeSource returns details for a single KnowledgeSource in the active organization.
func (a *App) GetKnowledgeSource(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge source")
	if err != nil {
		return nil
	}

	source, err := findByIDAndOrg[models.KnowledgeSource](a.DB, r, id, orgID, "Knowledge source")
	if err != nil {
		return nil
	}

	var chunkCount int64
	a.DB.Model(&models.KnowledgeChunk{}).
		Where("organization_id = ? AND source_id = ?", orgID, source.ID).
		Count(&chunkCount)
	source.ChunksCount = chunkCount

	var latestJob models.KnowledgeIngestionJob
	var latestJobPtr *models.KnowledgeIngestionJob
	if err := a.DB.Where("organization_id = ? AND source_id = ?", orgID, source.ID).
		Order("created_at DESC").
		First(&latestJob).Error; err == nil {
		latestJobPtr = &latestJob
	}

	return r.SendEnvelope(map[string]any{
		"source":     source,
		"latest_job": latestJobPtr,
	})
}

// DeleteKnowledgeSource soft-deletes a KnowledgeSource and its documents, chunks, and jobs.
func (a *App) DeleteKnowledgeSource(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionDelete)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "knowledge source")
	if err != nil {
		return nil
	}

	source, err := findByIDAndOrg[models.KnowledgeSource](a.DB, r, id, orgID, "Knowledge source")
	if err != nil {
		return nil
	}

	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("organization_id = ? AND source_id = ?", orgID, source.ID).
			Delete(&models.KnowledgeIngestionJob{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND source_id = ?", orgID, source.ID).
			Delete(&models.KnowledgeChunk{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND source_id = ?", orgID, source.ID).
			Delete(&models.KnowledgeDocument{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", orgID, source.ID).
			Delete(&models.KnowledgeSource{}).Error
	})
	if err != nil {
		a.Log.Error("Failed to delete knowledge source", "error", err, "source_id", source.ID)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete knowledge source", nil, "")
	}

	if source.StorageKey != "" {
		if delErr := a.knowledgeFileStore().Delete(context.Background(), source.StorageKey); delErr != nil {
			a.Log.Warn("Failed to delete knowledge source file", "error", delErr, "key", source.StorageKey)
		}
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionDeleted, source, nil)

	return r.SendEnvelope(map[string]any{
		"message": "Knowledge source deleted successfully",
	})
}

// UploadKnowledgeFileSource ingests a PDF, DOCX, TXT, Markdown, or CSV file asynchronously.
func (a *App) UploadKnowledgeFileSource(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	kbID, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, kbID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	fileHeader, err := r.RequestCtx.FormFile("file")
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "File is required (multipart field 'file')", nil, "")
	}
	if fileHeader.Size > knowledge.MaxSourceFileBytes {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, fmt.Sprintf("File exceeds %d MB limit", knowledge.MaxSourceFileBytes/(1024*1024)), nil, "")
	}

	f, err := fileHeader.Open()
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Failed to read uploaded file", nil, "")
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, knowledge.MaxSourceFileBytes+1))
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Failed to read uploaded file", nil, "")
	}

	ext, detectedMIME, err := knowledge.ValidateSourceFile(fileHeader.Filename, fileHeader.Header.Get("Content-Type"), data)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	safeName := knowledge.SanitizeFilename(fileHeader.Filename)
	title := strings.TrimSpace(string(r.RequestCtx.FormValue("title")))
	if title == "" {
		title = strings.TrimSuffix(safeName, filepath.Ext(safeName))
		if title == "" {
			title = safeName
		}
	}

	sourceID := uuid.New()
	storageKey := knowledge.BuildStorageKey(orgID, sourceID, safeName)
	store := a.knowledgeFileStore()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := store.Save(ctx, storageKey, detectedMIME, data); err != nil {
		a.Log.Error("Failed to store knowledge source file", "error", err, "kb_id", kb.ID)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to store uploaded file", nil, "")
	}

	source := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: sourceID},
		OrganizationID:  orgID,
		KnowledgeBaseID: kb.ID,
		Title:           title,
		SourceType:      models.KBSourceTypeFile,
		Status:          models.KBSourceStatusPending,
		FileName:        safeName,
		MimeType:        detectedMIME,
		FileSize:        int64(len(data)),
		StorageKey:      storageKey,
		ContentHash:     knowledge.ComputeSHA256(data),
		Metadata: models.JSONB{
			"extension": ext,
		},
		ActiveVersion: 1,
		CreatedByID:   &userID,
		UpdatedByID:   &userID,
	}

	if err := a.DB.Create(&source).Error; err != nil {
		_ = store.Delete(ctx, storageKey)
		a.Log.Error("Failed to save knowledge source record", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create knowledge source", nil, "")
	}

	job, err := a.createAndEnqueueKnowledgeJob(ctx, kb, &source, models.KBJobTypeIngest, 1)
	if err != nil {
		_ = a.DB.Model(&source).Updates(map[string]any{
			"status":        models.KBSourceStatusFailed,
			"error_message": "Failed to enqueue ingestion job",
		}).Error
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to enqueue ingestion job", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionCreated, nil, &source)

	return r.SendEnvelope(map[string]any{
		"source":  source,
		"job":     job,
		"message": "Knowledge file uploaded and queued for indexing",
	})
}

// CreateKnowledgeTextSource creates a manual text or FAQ source and queues it for indexing.
func (a *App) CreateKnowledgeTextSource(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	kbID, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, kbID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	var req CreateKnowledgeTextSourceRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Title is required", nil, "")
	}

	sourceType := strings.ToLower(strings.TrimSpace(req.SourceType))
	if sourceType == "" {
		if len(req.FAQs) > 0 {
			sourceType = models.KBSourceTypeFAQ
		} else {
			sourceType = models.KBSourceTypeText
		}
	}
	if sourceType != models.KBSourceTypeText && sourceType != models.KBSourceTypeFAQ {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "source_type must be text or faq", nil, "")
	}

	rawContent := strings.TrimSpace(req.Content)
	if sourceType == models.KBSourceTypeFAQ && len(req.FAQs) > 0 {
		encoded, err := json.Marshal(req.FAQs)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid FAQs payload", nil, "")
		}
		rawContent = string(encoded)
	}

	if _, err := knowledge.ExtractManualSections(title, sourceType, rawContent); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	source := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		KnowledgeBaseID: kb.ID,
		Title:           title,
		SourceType:      sourceType,
		Status:          models.KBSourceStatusPending,
		RawContent:      rawContent,
		ContentHash:     knowledge.ComputeSHA256([]byte(rawContent)),
		ActiveVersion:   1,
		CreatedByID:     &userID,
		UpdatedByID:     &userID,
	}

	if err := a.DB.Create(&source).Error; err != nil {
		a.Log.Error("Failed to create manual knowledge source", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create knowledge source", nil, "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	job, err := a.createAndEnqueueKnowledgeJob(ctx, kb, &source, models.KBJobTypeIngest, 1)
	if err != nil {
		_ = a.DB.Model(&source).Updates(map[string]any{
			"status":        models.KBSourceStatusFailed,
			"error_message": "Failed to enqueue ingestion job",
		}).Error
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to enqueue ingestion job", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionCreated, nil, &source)

	return r.SendEnvelope(map[string]any{
		"source":  source,
		"job":     job,
		"message": "Knowledge content queued for indexing",
	})
}

// RetryKnowledgeSource retries a failed knowledge source ingestion job.
func (a *App) RetryKnowledgeSource(r *fastglue.Request) error {
	return a.enqueueSourceReprocess(r, false)
}

// ReindexKnowledgeSource increments the target version and re-indexes an existing source atomically.
func (a *App) ReindexKnowledgeSource(r *fastglue.Request) error {
	return a.enqueueSourceReprocess(r, true)
}

func (a *App) enqueueSourceReprocess(r *fastglue.Request, incrementVersion bool) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	sourceID, err := parsePathUUID(r, "id", "knowledge source")
	if err != nil {
		return nil
	}

	source, err := findByIDAndOrg[models.KnowledgeSource](a.DB, r, sourceID, orgID, "Knowledge source")
	if err != nil {
		return nil
	}

	if source.Status == models.KBSourceStatusProcessing {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Source is currently processing", nil, "")
	}
	if !incrementVersion && source.Status == models.KBSourceStatusIndexed {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Source is already indexed; use reindex instead", nil, "")
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, source.KnowledgeBaseID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	jobType := models.KBJobTypeIngest
	targetVersion := source.ActiveVersion
	if targetVersion < 1 {
		targetVersion = 1
	}
	if incrementVersion {
		jobType = models.KBJobTypeReindex
		targetVersion = source.ActiveVersion + 1
	}

	if err := a.DB.Model(source).Updates(map[string]any{
		"status":        models.KBSourceStatusPending,
		"error_message": "",
		"updated_by_id": &userID,
	}).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update source status", nil, "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	job, err := a.createAndEnqueueKnowledgeJob(ctx, kb, source, jobType, targetVersion)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to enqueue ingestion job", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionUpdated, nil, map[string]any{
		"action":         jobType,
		"target_version": targetVersion,
	})

	return r.SendEnvelope(map[string]any{
		"source":  source,
		"job":     job,
		"message": "Knowledge source queued for " + jobType,
	})
}

// CreateKnowledgeURLSource validates a public URL and queues a bounded same-domain crawl.
func (a *App) CreateKnowledgeURLSource(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	kbID, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, kbID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	var req CreateKnowledgeURLSourceRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}

	parsedURL, err := knowledge.ValidatePublicCrawlURL(req.URL)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	respectRobots := true
	if req.RespectRobots != nil {
		respectRobots = *req.RespectRobots
	}
	opts := knowledge.NormalizeCrawlOptions(knowledge.CrawlOptions{
		MaxPages:      req.MaxPages,
		MaxDepth:      req.MaxDepth,
		RespectRobots: respectRobots,
	})

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = parsedURL.Hostname()
		if parsedURL.Path != "" && parsedURL.Path != "/" {
			title += parsedURL.Path
		}
	}

	source := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		KnowledgeBaseID: kb.ID,
		Title:           title,
		SourceType:      models.KBSourceTypeURL,
		Status:          models.KBSourceStatusPending,
		SourceURL:       parsedURL.String(),
		CrawlConfig: models.JSONB{
			"max_pages":      opts.MaxPages,
			"max_depth":      opts.MaxDepth,
			"respect_robots": opts.RespectRobots,
		},
		ActiveVersion: 1,
		CreatedByID:   &userID,
		UpdatedByID:   &userID,
	}

	if err := a.DB.Create(&source).Error; err != nil {
		a.Log.Error("Failed to create URL knowledge source", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create knowledge source", nil, "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	job, err := a.createAndEnqueueKnowledgeJob(ctx, kb, &source, models.KBJobTypeIngest, 1)
	if err != nil {
		_ = a.DB.Model(&source).Updates(map[string]any{
			"status":        models.KBSourceStatusFailed,
			"error_message": "Failed to enqueue crawl job",
		}).Error
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to enqueue crawl job", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionCreated, nil, &source)

	return r.SendEnvelope(map[string]any{
		"source":  source,
		"job":     job,
		"message": "Website URL queued for crawling and indexing",
	})
}

// RecrawlKnowledgeSource triggers a manual re-crawl for an existing URL source.
func (a *App) RecrawlKnowledgeSource(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionWrite)
	if err != nil {
		return nil
	}

	sourceID, err := parsePathUUID(r, "id", "knowledge source")
	if err != nil {
		return nil
	}

	source, err := findByIDAndOrg[models.KnowledgeSource](a.DB, r, sourceID, orgID, "Knowledge source")
	if err != nil {
		return nil
	}
	if source.SourceType != models.KBSourceTypeURL {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Only URL sources can be re-crawled", nil, "")
	}
	if source.Status == models.KBSourceStatusProcessing {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Source is currently processing", nil, "")
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, source.KnowledgeBaseID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	nextVersion := source.ActiveVersion + 1
	if nextVersion < 1 {
		nextVersion = 1
	}

	if err := a.DB.Model(source).Updates(map[string]any{
		"status":        models.KBSourceStatusPending,
		"error_message": "",
		"updated_by_id": &userID,
	}).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update source status", nil, "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	job, err := a.createAndEnqueueKnowledgeJob(ctx, kb, source, models.KBJobTypeRecrawl, nextVersion)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to enqueue re-crawl job", nil, "")
	}

	a.logAudit(orgID, userID, "knowledge_source", source.ID, models.AuditActionUpdated, nil, map[string]any{
		"action":         models.KBJobTypeRecrawl,
		"target_version": nextVersion,
	})

	return r.SendEnvelope(map[string]any{
		"source":  source,
		"job":     job,
		"message": "Website source queued for re-crawl",
	})
}

// TestSearchKnowledgeBase runs hybrid retrieval on a Knowledge Base for the admin playground.
func (a *App) TestSearchKnowledgeBase(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceKnowledgeBases, models.ActionRead)
	if err != nil {
		return nil
	}

	kbID, err := parsePathUUID(r, "id", "knowledge base")
	if err != nil {
		return nil
	}

	kb, err := findByIDAndOrg[models.KnowledgeBase](a.DB, r, kbID, orgID, "Knowledge base")
	if err != nil {
		return nil
	}

	var req TestSearchKnowledgeBaseRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if strings.TrimSpace(req.Query) == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Query is required", nil, "")
	}

	topK := req.TopK
	if topK <= 0 {
		topK = kb.TopK
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := knowledge.Retrieve(ctx, a.DB, a.HTTPClient, knowledge.RetrieveRequest{
		OrganizationID:  orgID,
		KnowledgeBaseID: []uuid.UUID{kb.ID},
		Query:           req.Query,
		TopK:            topK,
		MinScore:        req.MinScore,
		SourceTypes:     req.SourceTypes,
		SkipGrantCheck:  true,
		AllowPaused:     true,
	})
	if err != nil {
		a.Log.Error("Knowledge base test-search failed", "error", err, "kb_id", kb.ID)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to search knowledge base", nil, "")
	}

	return r.SendEnvelope(resp)
}
