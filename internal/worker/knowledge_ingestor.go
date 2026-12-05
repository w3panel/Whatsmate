package worker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/queue"
	"github.com/zerodha/logf"
	"gorm.io/gorm"
)

type permanentIngestError struct {
	err error
}

func (e permanentIngestError) Error() string { return e.err.Error() }
func (e permanentIngestError) Unwrap() error { return e.err }

// KnowledgeIngestor runs extraction, chunking, embedding, and atomic Postgres
// indexing for Knowledge Base sources.
type KnowledgeIngestor struct {
	DB               *gorm.DB
	FileStore        *knowledge.FileStore
	HTTPClient       *http.Client
	CrawlHTTPClient  *http.Client // nil uses safehttp.NewClient(nil, ...) with SSRF protection
	Log              logf.Logger
	EmbedderOverride knowledge.EmbeddingProvider
}

// Ingest processes a single KnowledgeIngestJob idempotently with atomic version
// activation and retry/failure state tracking in PostgreSQL.
func (ing *KnowledgeIngestor) Ingest(ctx context.Context, payload *queue.KnowledgeIngestJob) error {
	if payload == nil {
		return nil
	}

	var job models.KnowledgeIngestionJob
	if err := ing.DB.Where("id = ? AND organization_id = ?", payload.JobID, payload.OrganizationID).
		First(&job).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ing.Log.Warn("Knowledge ingestion job not found, skipping", "job_id", payload.JobID)
			return nil
		}
		return err
	}

	// Idempotent guard: already finished.
	if job.Status == models.KBJobStatusCompleted {
		return nil
	}

	var source models.KnowledgeSource
	if err := ing.DB.Where("id = ? AND organization_id = ?", payload.SourceID, payload.OrganizationID).
		First(&source).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ing.markJobTerminalFailed(&job, "Knowledge source no longer exists")
			return nil
		}
		return err
	}

	// Ignore stale jobs if a newer version has already been indexed.
	if source.Status == models.KBSourceStatusIndexed && source.ActiveVersion > payload.TargetVersion {
		now := time.Now()
		_ = ing.DB.Model(&job).Updates(map[string]any{
			"status":       models.KBJobStatusCompleted,
			"completed_at": &now,
		}).Error
		return nil
	}

	var kb models.KnowledgeBase
	if err := ing.DB.Where("id = ? AND organization_id = ?", payload.KnowledgeBaseID, payload.OrganizationID).
		First(&kb).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ing.markJobTerminalFailed(&job, "Knowledge base no longer exists")
			return nil
		}
		return err
	}

	startedAt := time.Now()
	attempts := job.Attempts + 1
	_ = ing.DB.Model(&job).Updates(map[string]any{
		"status":     models.KBJobStatusRunning,
		"attempts":   attempts,
		"started_at": &startedAt,
	}).Error
	_ = ing.DB.Model(&source).Updates(map[string]any{
		"status":        models.KBSourceStatusProcessing,
		"error_message": "",
	}).Error

	err := ing.runPipeline(ctx, &kb, &source, &job, payload.TargetVersion)
	if err == nil {
		return nil
	}

	var permErr permanentIngestError
	isPermanent := errors.As(err, &permErr)
	if isPermanent || attempts >= job.MaxAttempts {
		ing.markFailure(&job, &source, err.Error())
		return nil // ACK so permanently failed sources aren't re-delivered in a loop
	}

	// Transient failure with remaining retry attempts: record error and return
	// error so Redis keeps it pending (or let caller retry with backoff).
	_ = ing.DB.Model(&job).Updates(map[string]any{
		"status":        models.KBJobStatusQueued,
		"error_message": truncateError(err.Error()),
	}).Error
	return err
}

type preparedDocument struct {
	Title        string
	CanonicalURL string
	ContentHash  string
	Chunks       []knowledge.TextChunk
}

func (ing *KnowledgeIngestor) runPipeline(
	ctx context.Context,
	kb *models.KnowledgeBase,
	source *models.KnowledgeSource,
	job *models.KnowledgeIngestionJob,
	targetVersion int,
) error {
	docs, contentHash, sourceMeta, err := ing.prepareSourceDocuments(ctx, kb, source)
	if err != nil {
		return err
	}

	totalChunks := 0
	for _, d := range docs {
		totalChunks += len(d.Chunks)
	}
	if totalChunks == 0 {
		return permanentIngestError{err: fmt.Errorf("no extractable text chunks produced from source")}
	}

	embedder := ing.EmbedderOverride
	if embedder == nil {
		embedder, err = knowledge.ResolveOrgEmbedder(ing.DB, ing.HTTPClient, kb.OrganizationID, kb)
		if err != nil {
			return err
		}
	}

	var vectors [][]float32
	embedProvider := models.KBEmbeddingProviderFTSOnly
	embedModel := ""
	embedDim := 0

	if embedder != nil {
		if kb.EmbeddingDim > 0 && embedder.Dimension() != kb.EmbeddingDim {
			return permanentIngestError{
				err: fmt.Errorf("embedding dimension %d conflicts with knowledge base index dimension %d", embedder.Dimension(), kb.EmbeddingDim),
			}
		}
		texts := make([]string, 0, totalChunks)
		for _, d := range docs {
			for _, c := range d.Chunks {
				if c.Heading != "" {
					texts = append(texts, c.Heading+"\n\n"+c.Content)
				} else {
					texts = append(texts, c.Content)
				}
			}
		}
		vectors, err = embedder.Embed(ctx, texts)
		if err != nil {
			return fmt.Errorf("generate embeddings: %w", err)
		}
		if len(vectors) != totalChunks {
			return fmt.Errorf("embedding count mismatch: got %d for %d chunks", len(vectors), totalChunks)
		}
		embedProvider = embedder.Provider()
		embedModel = embedder.Model()
		embedDim = embedder.Dimension()
	}

	now := time.Now()
	var primaryDocID *uuid.UUID

	err = ing.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Deactivate prior versions for this source before activating the new documents.
		if err := tx.Model(&models.KnowledgeDocument{}).
			Where("organization_id = ? AND source_id = ? AND is_active = ?", kb.OrganizationID, source.ID, true).
			Update("is_active", false).Error; err != nil {
			return err
		}

		vecOffset := 0
		for docIdx, pdoc := range docs {
			docID := uuid.New()
			if docIdx == 0 {
				idCopy := docID
				primaryDocID = &idCopy
			}

			doc := models.KnowledgeDocument{
				BaseModel:        models.BaseModel{ID: docID},
				OrganizationID:   kb.OrganizationID,
				KnowledgeBaseID:  kb.ID,
				SourceID:         source.ID,
				Title:            pdoc.Title,
				CanonicalURL:     pdoc.CanonicalURL,
				ContentHash:      pdoc.ContentHash,
				Version:          targetVersion,
				IsActive:         true,
				ExtractionStatus: models.KBDocStatusIndexed,
				ChunkCount:       len(pdoc.Chunks),
				Metadata:         sourceMeta,
			}
			if err := tx.Create(&doc).Error; err != nil {
				return err
			}

			dbChunks := make([]models.KnowledgeChunk, len(pdoc.Chunks))
			for i, c := range pdoc.Chunks {
				dbChunks[i] = models.KnowledgeChunk{
					BaseModel:         models.BaseModel{ID: uuid.New()},
					OrganizationID:    kb.OrganizationID,
					KnowledgeBaseID:   kb.ID,
					SourceID:          source.ID,
					DocumentID:        docID,
					Version:           targetVersion,
					ChunkIndex:        c.ChunkIndex,
					Heading:           c.Heading,
					Content:           c.Content,
					TokenCount:        c.TokenCount,
					EmbeddingProvider: embedProvider,
					EmbeddingModel:    embedModel,
					EmbeddingDim:      embedDim,
					Metadata:          models.JSONB(c.Metadata),
				}
			}
			if err := tx.CreateInBatches(&dbChunks, 100).Error; err != nil {
				return err
			}

			if len(vectors) > 0 {
				for i := range dbChunks {
					lit := knowledge.FormatVectorLiteral(vectors[vecOffset+i])
					if err := tx.Exec(
						`UPDATE knowledge_chunks SET embedding = ?::vector WHERE id = ? AND organization_id = ?`,
						lit, dbChunks[i].ID, kb.OrganizationID,
					).Error; err != nil {
						return err
					}
				}
				vecOffset += len(dbChunks)
			}
		}

		// Purge older inactive chunk versions so stale vectors/FTS rows are never served.
		if err := tx.Unscoped().
			Where("organization_id = ? AND source_id = ? AND version < ?", kb.OrganizationID, source.ID, targetVersion).
			Delete(&models.KnowledgeChunk{}).Error; err != nil {
			return err
		}

		if err := tx.Model(source).Updates(map[string]any{
			"status":          models.KBSourceStatusIndexed,
			"error_message":   "",
			"content_hash":    contentHash,
			"metadata":        sourceMeta,
			"active_version":  targetVersion,
			"last_indexed_at": &now,
		}).Error; err != nil {
			return err
		}

		if embedDim > 0 && kb.EmbeddingDim == 0 {
			if err := tx.Model(kb).Updates(map[string]any{
				"embedding_model": embedModel,
				"embedding_dim":   embedDim,
			}).Error; err != nil {
				return err
			}
		}

		return tx.Model(job).Updates(map[string]any{
			"status":        models.KBJobStatusCompleted,
			"document_id":   primaryDocID,
			"error_message": "",
			"completed_at":  &now,
		}).Error
	})
	if err != nil {
		return fmt.Errorf("commit indexed chunks: %w", err)
	}

	ing.Log.Info("Knowledge source indexed",
		"kb_id", kb.ID,
		"source_id", source.ID,
		"version", targetVersion,
		"documents", len(docs),
		"chunks", totalChunks,
		"embedding_provider", embedProvider,
		"embedding_dim", embedDim,
	)
	return nil
}

func (ing *KnowledgeIngestor) prepareSourceDocuments(
	ctx context.Context,
	kb *models.KnowledgeBase,
	source *models.KnowledgeSource,
) ([]preparedDocument, string, models.JSONB, error) {
	meta := models.JSONB{}
	for k, v := range source.Metadata {
		meta[k] = v
	}

	switch source.SourceType {
	case models.KBSourceTypeFile:
		if ing.FileStore == nil || strings.TrimSpace(source.StorageKey) == "" {
			return nil, "", meta, permanentIngestError{err: fmt.Errorf("source file storage key is missing")}
		}
		data, err := ing.FileStore.Read(ctx, source.StorageKey)
		if err != nil {
			return nil, "", meta, fmt.Errorf("load stored file: %w", err)
		}
		ext := strings.ToLower(filepath.Ext(source.FileName))
		sections, err := knowledge.ExtractFileSections(ext, source.Title, data)
		if err != nil {
			return nil, "", meta, permanentIngestError{err: err}
		}
		hash := knowledge.ComputeSHA256(data)
		chunks := knowledge.ChunkSections(sections, kb.ChunkSize, kb.ChunkOverlap)
		return []preparedDocument{{
			Title:       source.Title,
			ContentHash: hash,
			Chunks:      chunks,
		}}, hash, meta, nil

	case models.KBSourceTypeText, models.KBSourceTypeFAQ:
		sections, err := knowledge.ExtractManualSections(source.Title, source.SourceType, source.RawContent)
		if err != nil {
			return nil, "", meta, permanentIngestError{err: err}
		}
		hash := knowledge.ComputeSHA256([]byte(source.RawContent))
		chunks := knowledge.ChunkSections(sections, kb.ChunkSize, kb.ChunkOverlap)
		return []preparedDocument{{
			Title:       source.Title,
			ContentHash: hash,
			Chunks:      chunks,
		}}, hash, meta, nil

	case models.KBSourceTypeURL:
		opts := crawlOptionsFromSource(source, ing.CrawlHTTPClient)
		res, err := knowledge.CrawlWebsite(ctx, source.SourceURL, opts)
		if err != nil {
			return nil, "", meta, err
		}

		docs := make([]preparedDocument, 0, len(res.Pages))
		var hashInput strings.Builder
		var crawledURLs []string
		for _, p := range res.Pages {
			chunks := knowledge.ChunkSections(p.Sections, kb.ChunkSize, kb.ChunkOverlap)
			if len(chunks) == 0 {
				continue
			}
			docs = append(docs, preparedDocument{
				Title:        p.Title,
				CanonicalURL: p.CanonicalURL,
				ContentHash:  p.ContentHash,
				Chunks:       chunks,
			})
			hashInput.WriteString(p.CanonicalURL)
			hashInput.WriteByte(':')
			hashInput.WriteString(p.ContentHash)
			hashInput.WriteByte('\n')
			crawledURLs = append(crawledURLs, p.CanonicalURL)
		}
		meta["pages_crawled"] = len(docs)
		meta["pages_failed"] = len(res.FailedURLs)
		meta["crawled_urls"] = crawledURLs
		if len(res.FailedURLs) > 0 {
			meta["failed_urls"] = res.FailedURLs
		}
		return docs, knowledge.ComputeSHA256([]byte(hashInput.String())), meta, nil

	default:
		return nil, "", meta, permanentIngestError{err: fmt.Errorf("source_type %q ingestion is not supported", source.SourceType)}
	}
}

func crawlOptionsFromSource(source *models.KnowledgeSource, client *http.Client) knowledge.CrawlOptions {
	opts := knowledge.CrawlOptions{
		MaxPages:      knowledge.DefaultCrawlMaxPages,
		MaxDepth:      knowledge.DefaultCrawlMaxDepth,
		RespectRobots: true,
		HTTPClient:    client,
	}
	if source.CrawlConfig != nil {
		if v, ok := intFromAny(source.CrawlConfig["max_pages"]); ok {
			opts.MaxPages = v
		}
		if v, ok := intFromAny(source.CrawlConfig["max_depth"]); ok {
			opts.MaxDepth = v
		}
		if v, ok := source.CrawlConfig["respect_robots"].(bool); ok {
			opts.RespectRobots = v
		}
	}
	return knowledge.NormalizeCrawlOptions(opts)
}

func intFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func (ing *KnowledgeIngestor) markJobTerminalFailed(job *models.KnowledgeIngestionJob, reason string) {
	now := time.Now()
	_ = ing.DB.Model(job).Updates(map[string]any{
		"status":        models.KBJobStatusFailed,
		"error_message": truncateError(reason),
		"completed_at":  &now,
	}).Error
}

func (ing *KnowledgeIngestor) markFailure(job *models.KnowledgeIngestionJob, source *models.KnowledgeSource, reason string) {
	now := time.Now()
	msg := truncateError(reason)
	_ = ing.DB.Model(job).Updates(map[string]any{
		"status":        models.KBJobStatusFailed,
		"error_message": msg,
		"completed_at":  &now,
	}).Error
	_ = ing.DB.Model(source).Updates(map[string]any{
		"status":        models.KBSourceStatusFailed,
		"error_message": msg,
	}).Error
}

func truncateError(s string) string {
	const maxLen = 1000
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
