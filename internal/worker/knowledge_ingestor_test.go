package worker_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/queue"
	"github.com/shridarpatil/whatomate/internal/worker"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubEmbedder struct {
	provider string
	model    string
	dim      int
	err      error
}

func (s *stubEmbedder) Provider() string { return s.provider }
func (s *stubEmbedder) Model() string    { return s.model }
func (s *stubEmbedder) Dimension() int   { return s.dim }
func (s *stubEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if s.err != nil {
		return nil, s.err
	}
	vecs := make([][]float32, len(texts))
	for i := range texts {
		v := make([]float32, s.dim)
		v[0] = 1.0
		if s.dim > 1 {
			v[1] = float32(i) * 0.01
		}
		vecs[i] = v
	}
	return vecs, nil
}

func TestKnowledgeIngestor_IngestAndReindexAtomicVersion(t *testing.T) {
	db := testutil.SetupTestDB(t)
	org := testutil.CreateTestOrganization(t, db)
	dir := t.TempDir()
	store := knowledge.NewFileStore(&config.StorageConfig{Type: "local", LocalPath: dir}, nil)

	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    org.ID,
		Name:              "Support Docs",
		Status:            models.KBStatusActive,
		EmbeddingProvider: models.KBEmbeddingProviderAuto,
		ChunkSize:         800,
		ChunkOverlap:      120,
		TopK:              5,
	}
	require.NoError(t, db.Create(&kb).Error)

	src := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Shipping Policy",
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusPending,
		RawContent:      "# Delivery\nStandard shipping takes 3 business days.\n\n# Returns\nFree returns within 30 days.",
		ActiveVersion:   1,
	}
	require.NoError(t, db.Create(&src).Error)

	job1 := models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeIngest,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   1,
		MaxAttempts:     3,
	}
	require.NoError(t, db.Create(&job1).Error)

	ingestor := &worker.KnowledgeIngestor{
		DB:        db,
		FileStore: store,
		Log:       testutil.NopLogger(),
		EmbedderOverride: &stubEmbedder{
			provider: models.KBEmbeddingProviderGoogle,
			model:    models.DefaultGoogleEmbeddingModel,
			dim:      768,
		},
	}

	err := ingestor.Ingest(context.Background(), &queue.KnowledgeIngestJob{
		JobID:           job1.ID,
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeIngest,
		TargetVersion:   1,
	})
	require.NoError(t, err)

	// Verify source & job states and KB dim lock
	var reloadedSrc models.KnowledgeSource
	require.NoError(t, db.First(&reloadedSrc, "id = ?", src.ID).Error)
	assert.Equal(t, models.KBSourceStatusIndexed, reloadedSrc.Status)
	assert.Equal(t, 1, reloadedSrc.ActiveVersion)
	assert.NotNil(t, reloadedSrc.LastIndexedAt)

	var reloadedKB models.KnowledgeBase
	require.NoError(t, db.First(&reloadedKB, "id = ?", kb.ID).Error)
	assert.Equal(t, 768, reloadedKB.EmbeddingDim)
	assert.Equal(t, models.DefaultGoogleEmbeddingModel, reloadedKB.EmbeddingModel)

	// Verify Postgres generated tsvector & pgvector cosine query work
	var ftsHits int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM knowledge_chunks WHERE organization_id = ? AND knowledge_base_id = ? AND search_vector @@ plainto_tsquery('english', 'shipping')`,
		org.ID, kb.ID,
	).Scan(&ftsHits).Error)
	assert.Equal(t, int64(1), ftsHits)

	queryVec := "[" + strings.TrimSuffix(strings.Repeat("0,", 767), ",") + "]"
	queryVec = "[1.0," + strings.TrimSuffix(strings.Repeat("0,", 767), ",") + "]"
	var vecHits int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM knowledge_chunks WHERE organization_id = ? AND embedding_dim = 768 AND (embedding::vector(768) <=> ?::vector(768)) < 0.5`,
		org.ID, queryVec,
	).Scan(&vecHits).Error)
	assert.Equal(t, int64(2), vecHits)

	// Re-index as version 2 with updated text
	require.NoError(t, db.Model(&reloadedSrc).Update("raw_content", "# Express\nExpress shipping arrives next day.").Error)
	job2 := models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeReindex,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   2,
		MaxAttempts:     3,
	}
	require.NoError(t, db.Create(&job2).Error)

	require.NoError(t, ingestor.Ingest(context.Background(), &queue.KnowledgeIngestJob{
		JobID:           job2.ID,
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeReindex,
		TargetVersion:   2,
	}))

	// Version 1 document deactivated, version 2 active, old chunks purged
	var activeDocs, inactiveDocs, oldChunks, newChunks int64
	db.Model(&models.KnowledgeDocument{}).Where("source_id = ? AND is_active = ?", src.ID, true).Count(&activeDocs)
	db.Model(&models.KnowledgeDocument{}).Where("source_id = ? AND is_active = ?", src.ID, false).Count(&inactiveDocs)
	db.Model(&models.KnowledgeChunk{}).Where("source_id = ? AND version = 1", src.ID).Count(&oldChunks)
	db.Model(&models.KnowledgeChunk{}).Where("source_id = ? AND version = 2", src.ID).Count(&newChunks)
	assert.Equal(t, int64(1), activeDocs)
	assert.Equal(t, int64(1), inactiveDocs)
	assert.Equal(t, int64(0), oldChunks)
	assert.Equal(t, int64(1), newChunks)
}

func TestKnowledgeIngestor_FailureAndRedisStreamRoundTrip(t *testing.T) {
	db := testutil.SetupTestDB(t)
	rdb := testutil.SetupTestRedis(t)
	if rdb == nil {
		t.Skip("TEST_REDIS_URL not set, skipping Redis stream test")
	}

	org := testutil.CreateTestOrganization(t, db)
	dir := t.TempDir()
	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    org.ID,
		Name:              "Stream KB",
		Status:            models.KBStatusActive,
		EmbeddingProvider: models.KBEmbeddingProviderFTSOnly,
		ChunkSize:         800,
		ChunkOverlap:      120,
		TopK:              5,
	}
	require.NoError(t, db.Create(&kb).Error)

	src := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Stream Article",
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusPending,
		RawContent:      "Dedicated whatomate:knowledge Redis stream processing.",
		ActiveVersion:   1,
	}
	require.NoError(t, db.Create(&src).Error)

	job := models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeIngest,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   1,
		MaxAttempts:     3,
	}
	require.NoError(t, db.Create(&job).Error)

	// Verify transient error increments attempts and marks failed at MaxAttempts
	failingIngestor := &worker.KnowledgeIngestor{
		DB:               db,
		FileStore:        knowledge.NewFileStore(&config.StorageConfig{Type: "local", LocalPath: dir}, nil),
		Log:              testutil.NopLogger(),
		EmbedderOverride: &stubEmbedder{provider: "openai", model: "text-embedding-3-small", dim: 1536, err: fmt.Errorf("upstream 503")},
	}
	require.Error(t, failingIngestor.Ingest(context.Background(), &queue.KnowledgeIngestJob{
		JobID: job.ID, OrganizationID: org.ID, KnowledgeBaseID: kb.ID, SourceID: src.ID, TargetVersion: 1,
	}))
	var afterAttempt1 models.KnowledgeIngestionJob
	require.NoError(t, db.First(&afterAttempt1, "id = ?", job.ID).Error)
	assert.Equal(t, 1, afterAttempt1.Attempts)
	assert.Equal(t, models.KBJobStatusQueued, afterAttempt1.Status)

	// Now test end-to-end Redis Stream consumption with KnowledgeWorker
	kq := queue.NewKnowledgeRedisQueue(rdb, testutil.NopLogger())
	kw, err := worker.NewKnowledgeWorker(&config.Config{
		Storage: config.StorageConfig{Type: "local", LocalPath: dir},
	}, db, rdb, nil, nil, testutil.NopLogger())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = kw.Run(ctx)
	}()

	require.NoError(t, kq.EnqueueKnowledgeIngest(ctx, &queue.KnowledgeIngestJob{
		JobID:           job.ID,
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeIngest,
		TargetVersion:   1,
	}))

	require.Eventually(t, func() bool {
		var s models.KnowledgeSource
		if err := db.First(&s, "id = ?", src.ID).Error; err != nil {
			return false
		}
		return s.Status == models.KBSourceStatusIndexed
	}, 5*time.Second, 100*time.Millisecond)
	cancel()
	_ = kw.Close()
}

func TestKnowledgeIngestor_URLCrawlAndRecrawl(t *testing.T) {
	db := testutil.SetupTestDB(t)
	org := testutil.CreateTestOrganization(t, db)
	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    org.ID,
		Name:              "Docs Crawl KB",
		Status:            models.KBStatusActive,
		EmbeddingProvider: models.KBEmbeddingProviderFTSOnly,
		ChunkSize:         800,
		ChunkOverlap:      120,
		TopK:              5,
	}
	require.NoError(t, db.Create(&kb).Error)

	versionTag := "v1"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.WriteHeader(http.StatusNotFound)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(fmt.Sprintf(`<html><head><title>Home</title></head><body><h1>Docs %s</h1><p>Welcome page.</p><a href="/faq">FAQ</a></body></html>`, versionTag)))
		case "/faq":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(fmt.Sprintf(`<html><head><title>FAQ</title></head><body><p>Answers %s.</p></body></html>`, versionTag)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	baseHost := strings.TrimPrefix(srv.URL, "http://")
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, baseHost)
			},
		},
	}

	src := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Company Docs",
		SourceType:      models.KBSourceTypeURL,
		SourceURL:       "http://docs.example.test/",
		Status:          models.KBSourceStatusPending,
		CrawlConfig:     models.JSONB{"max_pages": 5, "max_depth": 1, "respect_robots": true},
		ActiveVersion:   1,
	}
	require.NoError(t, db.Create(&src).Error)

	job1 := models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeIngest,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   1,
		MaxAttempts:     3,
	}
	require.NoError(t, db.Create(&job1).Error)

	ingestor := &worker.KnowledgeIngestor{
		DB:              db,
		CrawlHTTPClient: client,
		Log:             testutil.NopLogger(),
	}
	require.NoError(t, ingestor.Ingest(context.Background(), &queue.KnowledgeIngestJob{
		JobID: job1.ID, OrganizationID: org.ID, KnowledgeBaseID: kb.ID, SourceID: src.ID, JobType: models.KBJobTypeIngest, TargetVersion: 1,
	}))

	var activeDocs, activeChunks int64
	db.Model(&models.KnowledgeDocument{}).Where("source_id = ? AND is_active = true", src.ID).Count(&activeDocs)
	db.Model(&models.KnowledgeChunk{}).Where("source_id = ? AND version = 1", src.ID).Count(&activeChunks)
	assert.Equal(t, int64(2), activeDocs)
	assert.Equal(t, int64(2), activeChunks)

	// Re-crawl as version 2
	versionTag = "v2"
	job2 := models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		JobType:         models.KBJobTypeRecrawl,
		Status:          models.KBJobStatusQueued,
		TargetVersion:   2,
		MaxAttempts:     3,
	}
	require.NoError(t, db.Create(&job2).Error)

	require.NoError(t, ingestor.Ingest(context.Background(), &queue.KnowledgeIngestJob{
		JobID: job2.ID, OrganizationID: org.ID, KnowledgeBaseID: kb.ID, SourceID: src.ID, JobType: models.KBJobTypeRecrawl, TargetVersion: 2,
	}))

	var v1Chunks, v2Chunks, v2Docs int64
	db.Model(&models.KnowledgeChunk{}).Where("source_id = ? AND version = 1", src.ID).Count(&v1Chunks)
	db.Model(&models.KnowledgeChunk{}).Where("source_id = ? AND version = 2", src.ID).Count(&v2Chunks)
	db.Model(&models.KnowledgeDocument{}).Where("source_id = ? AND version = 2 AND is_active = true", src.ID).Count(&v2Docs)
	assert.Equal(t, int64(0), v1Chunks)
	assert.Equal(t, int64(2), v2Chunks)
	assert.Equal(t, int64(2), v2Docs)
}
