package knowledge_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/safehttp"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fixedQueryEmbedder struct {
	vec []float32
}

func (f *fixedQueryEmbedder) Provider() string { return models.KBEmbeddingProviderGoogle }
func (f *fixedQueryEmbedder) Model() string    { return models.DefaultGoogleEmbeddingModel }
func (f *fixedQueryEmbedder) Dimension() int   { return len(f.vec) }
func (f *fixedQueryEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = f.vec
	}
	return out, nil
}

func unitVec768(idx0, idx1 float32) []float32 {
	v := make([]float32, 768)
	v[0] = idx0
	v[1] = idx1
	return v
}

func TestRetrieve_HybridRankingTenantIsolationAndGrants(t *testing.T) {
	db := testutil.SetupTestDB(t)
	org1 := testutil.CreateTestOrganization(t, db)
	org2 := testutil.CreateTestOrganization(t, db)

	seedChunk := func(orgID uuid.UUID, kbName, status, title, content string, vec []float32) (models.KnowledgeBase, models.KnowledgeSource) {
		kb := models.KnowledgeBase{
			BaseModel:         models.BaseModel{ID: uuid.New()},
			OrganizationID:    orgID,
			Name:              kbName,
			Status:            status,
			EmbeddingProvider: models.KBEmbeddingProviderGoogle,
			EmbeddingModel:    models.DefaultGoogleEmbeddingModel,
			EmbeddingDim:      768,
			ChunkSize:         800,
			ChunkOverlap:      120,
			TopK:              5,
		}
		require.NoError(t, db.Create(&kb).Error)

		src := models.KnowledgeSource{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  orgID,
			KnowledgeBaseID: kb.ID,
			Title:           title,
			SourceType:      models.KBSourceTypeText,
			Status:          models.KBSourceStatusIndexed,
			ActiveVersion:   1,
		}
		require.NoError(t, db.Create(&src).Error)

		doc := models.KnowledgeDocument{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  orgID,
			KnowledgeBaseID: kb.ID,
			SourceID:        src.ID,
			Title:           title,
			Version:         1,
			IsActive:        true,
		}
		require.NoError(t, db.Create(&doc).Error)

		chunk := models.KnowledgeChunk{
			BaseModel:         models.BaseModel{ID: uuid.New()},
			OrganizationID:    orgID,
			KnowledgeBaseID:   kb.ID,
			SourceID:          src.ID,
			DocumentID:        doc.ID,
			Version:           1,
			ChunkIndex:        0,
			Heading:           title,
			Content:           content,
			TokenCount:        10,
			EmbeddingProvider: models.KBEmbeddingProviderGoogle,
			EmbeddingModel:    models.DefaultGoogleEmbeddingModel,
			EmbeddingDim:      768,
		}
		require.NoError(t, db.Create(&chunk).Error)
		require.NoError(t, db.Exec(
			`UPDATE knowledge_chunks SET embedding = ?::vector WHERE id = ?`,
			knowledge.FormatVectorLiteral(vec), chunk.ID,
		).Error)
		return kb, src
	}

	kb1, src1 := seedChunk(org1.ID, "Org1 Policies", models.KBStatusActive, "Return Policy",
		"Customers may return damaged earbuds within 30 days for a full refund.", unitVec768(1.0, 0.0))
	// Add a second chunk in KB1 that matches semantically (vec) but not keyword
	docExtra := models.KnowledgeDocument{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org1.ID,
		KnowledgeBaseID: kb1.ID,
		SourceID:        src1.ID,
		Title:           "Exchange Info",
		Version:         1,
		IsActive:        true,
	}
	require.NoError(t, db.Create(&docExtra).Error)
	chunkExtra := models.KnowledgeChunk{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    org1.ID,
		KnowledgeBaseID:   kb1.ID,
		SourceID:          src1.ID,
		DocumentID:        docExtra.ID,
		Version:           1,
		ChunkIndex:        1,
		Heading:           "Exchange Info",
		Content:           "Warranty replacements ship free of charge.",
		TokenCount:        8,
		EmbeddingProvider: models.KBEmbeddingProviderGoogle,
		EmbeddingModel:    models.DefaultGoogleEmbeddingModel,
		EmbeddingDim:      768,
	}
	require.NoError(t, db.Create(&chunkExtra).Error)
	require.NoError(t, db.Exec(
		`UPDATE knowledge_chunks SET embedding = ?::vector WHERE id = ?`,
		knowledge.FormatVectorLiteral(unitVec768(0.95, 0.05)), chunkExtra.ID,
	).Error)

	// Ungranted KB in Org1 and granted KB in Org2 (same content!)
	kb2Ungranted, _ := seedChunk(org1.ID, "Org1 Internal HR", models.KBStatusActive, "Secret HR",
		"Internal refund approval escalation matrix.", unitVec768(1.0, 0.0))
	kb3Org2, _ := seedChunk(org2.ID, "Org2 Policies", models.KBStatusActive, "Org2 Refund",
		"Org2 refund policy for damaged earbuds.", unitVec768(1.0, 0.0))

	// Grant chatbot access only to kb1, and sales_agent access only to smart-sales-assistant on kb1
	require.NoError(t, db.Create(&models.KnowledgeBaseGrant{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org1.ID,
		KnowledgeBaseID: kb1.ID,
		ModuleKey:       models.KBModuleChatbot,
		Permission:      models.KBGrantQuery,
		Enabled:         true,
	}).Error)
	require.NoError(t, db.Create(&models.KnowledgeBaseGrant{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org1.ID,
		KnowledgeBaseID: kb1.ID,
		ModuleKey:       models.KBModuleSalesAgent,
		AgentID:         "smart-sales-assistant",
		Permission:      models.KBGrantQuery,
		Enabled:         true,
	}).Error)
	// Grant Org2's kb3 to chatbot in Org2
	require.NoError(t, db.Create(&models.KnowledgeBaseGrant{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org2.ID,
		KnowledgeBaseID: kb3Org2.ID,
		ModuleKey:       models.KBModuleChatbot,
		Permission:      models.KBGrantQuery,
		Enabled:         true,
	}).Error)

	embedder := &fixedQueryEmbedder{vec: unitVec768(1.0, 0.0)}

	t.Run("hybrid retrieval ranks dual-matched chunk first and enforces tenant + grant isolation", func(t *testing.T) {
		resp, err := knowledge.Retrieve(context.Background(), db, nil, knowledge.RetrieveRequest{
			OrganizationID:   org1.ID,
			ModuleKey:        models.KBModuleChatbot,
			Query:            "refund damaged earbuds",
			TopK:             5,
			EmbedderOverride: embedder,
		})
		require.NoError(t, err)
		assert.Equal(t, "hybrid", resp.Mode)
		require.Len(t, resp.Results, 2)
		// Dual vector+FTS hit ranks first
		assert.Contains(t, resp.Results[0].Content, "damaged earbuds")
		assert.Greater(t, resp.Results[0].VectorScore, 0.99)
		assert.Greater(t, resp.Results[0].FTSScore, 0.0)
		for _, r := range resp.Results {
			assert.Equal(t, kb1.ID, r.KnowledgeBaseID)
			assert.NotEqual(t, kb2Ungranted.ID, r.KnowledgeBaseID)
			assert.NotEqual(t, kb3Org2.ID, r.KnowledgeBaseID)
		}
	})

	t.Run("agent-scoped grant rejects unauthorized agent", func(t *testing.T) {
		resp, err := knowledge.Retrieve(context.Background(), db, nil, knowledge.RetrieveRequest{
			OrganizationID:   org1.ID,
			ModuleKey:        models.KBModuleSalesAgent,
			AgentID:          "other-agent",
			Query:            "refund",
			TopK:             5,
			EmbedderOverride: embedder,
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Results)

		respAllowed, err := knowledge.Retrieve(context.Background(), db, nil, knowledge.RetrieveRequest{
			OrganizationID:   org1.ID,
			ModuleKey:        models.KBModuleSalesAgent,
			AgentID:          "smart-sales-assistant",
			Query:            "refund",
			TopK:             5,
			EmbedderOverride: embedder,
		})
		require.NoError(t, err)
		require.NotEmpty(t, respAllowed.Results)
	})

	t.Run("explicitly requesting ungranted KB returns empty", func(t *testing.T) {
		resp, err := knowledge.Retrieve(context.Background(), db, nil, knowledge.RetrieveRequest{
			OrganizationID:   org1.ID,
			KnowledgeBaseID:  []uuid.UUID{kb2Ungranted.ID},
			ModuleKey:        models.KBModuleChatbot,
			Query:            "escalation",
			TopK:             5,
			EmbedderOverride: embedder,
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Results)
	})

	t.Run("empty query or missing hits handled cleanly", func(t *testing.T) {
		resp, err := knowledge.Retrieve(context.Background(), db, nil, knowledge.RetrieveRequest{
			OrganizationID: org1.ID,
			ModuleKey:      models.KBModuleChatbot,
			Query:          "xylophonequantumunmatchedterm",
			TopK:           5,
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Results)
	})
}

func TestValidatePublicCrawlURL_And_SSRFProtection(t *testing.T) {
	badURLs := []string{
		"",
		"ftp://example.com/file.txt",
		"file:///etc/passwd",
		"http://localhost:8080/admin",
		"http://127.0.0.1:8080/",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/internal",
		"http://192.168.1.10/router",
		"http://user:pass@example.com/",
		"http://db.internal/status",
	}
	for _, u := range badURLs {
		_, err := knowledge.ValidatePublicCrawlURL(u)
		assert.Error(t, err, "expected URL to be rejected: %s", u)
	}

	u, err := knowledge.ValidatePublicCrawlURL("https://docs.example.com/guide#section")
	require.NoError(t, err)
	assert.Equal(t, "https://docs.example.com/guide", u.String())

	// Verify safehttp dialer blocks loopback when crawling without test override
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>Secret</body></html>"))
	}))
	defer srv.Close()

	_, err = safehttp.NewClient(nil, 2*time.Second).Get(srv.URL)
	require.Error(t, err)
	assert.True(t, errors.Is(err, safehttp.ErrBlocked))
}

func TestCrawlWebsite_SameDomainRobotsLimitsAndHTML(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /private\n"))
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Help Center</title></head><body>
				<nav>Menu Home Contact</nav>
				<script>console.log("ignore")</script>
				<h1>Getting Started</h1>
				<p>Welcome to the product help center.</p>
				<a href="/pricing">Pricing</a>
				<a href="/private/secret">Private</a>
				<a href="https://external.example.org/other">External</a>
				<footer>Copyright 2026</footer>
			</body></html>`))
		case "/pricing":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>Pricing</title></head><body>
				<h2>Plans</h2><p>Starter plan is $29 per month.</p>
				<a href="/deep">Deep Page</a>
			</body></html>`))
		case "/deep":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>Deep</title></head><body><p>Should respect max_depth or max_pages.</p></body></html>`))
		case "/private/secret":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body>Secret page should never be crawled</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Map synthetic public-looking hostname to httptest server via DialContext without altering req.URL.
	srvURL := strings.Replace(srv.URL, "127.0.0.1", "docs.example.test", 1)
	srvAddr := strings.TrimPrefix(srv.URL, "http://")
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, srvAddr)
			},
		},
		Timeout: 5 * time.Second,
	}

	res, err := knowledge.CrawlWebsite(context.Background(), srvURL+"/", knowledge.CrawlOptions{
		MaxPages:      5,
		MaxDepth:      1,
		RespectRobots: true,
		HTTPClient:    client,
	})
	require.NoError(t, err)
	require.Len(t, res.Pages, 2)

	// Root + /pricing crawled; script/nav/footer stripped; /deep skipped (depth 2 > MaxDepth 1); /private blocked by robots.txt
	assert.Equal(t, "Help Center", res.Pages[0].Title)
	assert.Contains(t, res.Pages[0].Sections[0].Content, "product help center")
	assert.NotContains(t, res.Pages[0].Sections[0].Content, "console.log")
	assert.NotContains(t, res.Pages[0].Sections[0].Content, "Menu Home")

	assert.Equal(t, "Pricing", res.Pages[1].Title)
	assert.Contains(t, res.Pages[1].Sections[0].Content, "$29 per month")

	assert.Contains(t, res.FailedURLs[srvURL+"/private/secret"], "robots.txt")
}
