package handlers_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/handlers"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/queue"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type spyKnowledgeQueue struct {
	jobs []*queue.KnowledgeIngestJob
}

func (s *spyKnowledgeQueue) EnqueueKnowledgeIngest(_ context.Context, job *queue.KnowledgeIngestJob) error {
	s.jobs = append(s.jobs, job)
	return nil
}

func (s *spyKnowledgeQueue) Close() error { return nil }

func newMultipartFileRequest(t *testing.T, fieldName, filename string, content []byte, extraFields map[string]string) *fastglue.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fieldName, filename)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	for k, v := range extraFields {
		require.NoError(t, writer.WriteField(k, v))
	}
	require.NoError(t, writer.Close())

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.Header.SetContentType(writer.FormDataContentType())
	ctx.Request.SetBody(body.Bytes())
	return &fastglue.Request{RequestCtx: ctx}
}

func createTestKB(t *testing.T, app *handlers.App, orgID uuid.UUID, name string) models.KnowledgeBase {
	t.Helper()
	kb := models.KnowledgeBase{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    orgID,
		Name:              name,
		Description:       "Test knowledge base",
		Status:            models.KBStatusActive,
		EmbeddingProvider: models.KBEmbeddingProviderAuto,
		ChunkSize:         models.DefaultKBChunkSize,
		ChunkOverlap:      models.DefaultKBChunkOverlap,
		TopK:              models.DefaultKBTopK,
	}
	require.NoError(t, app.DB.Create(&kb).Error)
	return kb
}

func TestApp_KnowledgeBase_CRUD(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := chatbotTestUserWithPerms(t, app, org.ID,
		"knowledge_bases:read", "knowledge_bases:write", "knowledge_bases:delete",
	)

	var createdID string

	t.Run("create knowledge base with defaults", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"name":        "Product FAQ",
			"description": "Policies and product specs",
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		require.NoError(t, app.CreateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				KnowledgeBase handlers.KnowledgeBaseResponse `json:"knowledge_base"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		kb := resp.Data.KnowledgeBase
		assert.NotEmpty(t, kb.ID)
		assert.Equal(t, "Product FAQ", kb.Name)
		assert.Equal(t, models.KBStatusActive, kb.Status)
		assert.Equal(t, models.KBEmbeddingProviderAuto, kb.EmbeddingProvider)
		assert.Equal(t, models.DefaultKBChunkSize, kb.ChunkSize)
		assert.Equal(t, models.DefaultKBChunkOverlap, kb.ChunkOverlap)
		assert.Equal(t, models.DefaultKBTopK, kb.TopK)
		createdID = kb.ID
	})

	t.Run("duplicate name returns conflict", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"name": "product faq",
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		require.NoError(t, app.CreateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))
	})

	t.Run("validation rejects missing name or bad embedding", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{"name": "   "})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		require.NoError(t, app.CreateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))

		req = testutil.NewJSONRequest(t, map[string]any{
			"name":               "Bad Embed",
			"embedding_provider": "anthropic",
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		require.NoError(t, app.CreateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("list and get knowledge base", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		req.RequestCtx.QueryArgs().Set("search", "FAQ")
		testutil.SetAuthContext(req, org.ID, admin.ID)
		require.NoError(t, app.ListKnowledgeBases(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var listResp struct {
			Data struct {
				KnowledgeBases []handlers.KnowledgeBaseResponse `json:"knowledge_bases"`
				Total          int64                            `json:"total"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &listResp)
		assert.Equal(t, int64(1), listResp.Data.Total)
		require.Len(t, listResp.Data.KnowledgeBases, 1)
		assert.Equal(t, createdID, listResp.Data.KnowledgeBases[0].ID)

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", createdID)
		require.NoError(t, app.GetKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	})

	t.Run("update knowledge base", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"name":               "Updated FAQ",
			"status":             models.KBStatusPaused,
			"embedding_provider": models.KBEmbeddingProviderOpenAI,
			"chunk_size":         1000,
			"chunk_overlap":      150,
			"top_k":              8,
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", createdID)
		require.NoError(t, app.UpdateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				KnowledgeBase handlers.KnowledgeBaseResponse `json:"knowledge_base"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, "Updated FAQ", resp.Data.KnowledgeBase.Name)
		assert.Equal(t, models.KBStatusPaused, resp.Data.KnowledgeBase.Status)
		assert.Equal(t, models.KBEmbeddingProviderOpenAI, resp.Data.KnowledgeBase.EmbeddingProvider)
		assert.Equal(t, models.DefaultOpenAIEmbeddingModel, resp.Data.KnowledgeBase.EmbeddingModel)
		assert.Equal(t, models.DefaultOpenAIEmbeddingDim, resp.Data.KnowledgeBase.EmbeddingDim)
		assert.Equal(t, 1000, resp.Data.KnowledgeBase.ChunkSize)
	})

	t.Run("delete cascades to dependent records", func(t *testing.T) {
		kbUUID := uuid.MustParse(createdID)
		src := models.KnowledgeSource{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			KnowledgeBaseID: kbUUID,
			Title:           "Manual FAQ",
			SourceType:      models.KBSourceTypeFAQ,
			Status:          models.KBSourceStatusIndexed,
		}
		require.NoError(t, app.DB.Create(&src).Error)

		doc := models.KnowledgeDocument{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			KnowledgeBaseID: kbUUID,
			SourceID:        src.ID,
			Title:           "Manual FAQ",
			Version:         1,
			IsActive:        true,
		}
		require.NoError(t, app.DB.Create(&doc).Error)

		chunk := models.KnowledgeChunk{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			KnowledgeBaseID: kbUUID,
			SourceID:        src.ID,
			DocumentID:      doc.ID,
			Version:         1,
			ChunkIndex:      0,
			Content:         "We accept returns within 30 days.",
		}
		require.NoError(t, app.DB.Create(&chunk).Error)

		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", createdID)
		require.NoError(t, app.DeleteKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var kbCount, srcCount, docCount, chunkCount int64
		app.DB.Model(&models.KnowledgeBase{}).Where("id = ?", kbUUID).Count(&kbCount)
		app.DB.Model(&models.KnowledgeSource{}).Where("knowledge_base_id = ?", kbUUID).Count(&srcCount)
		app.DB.Model(&models.KnowledgeDocument{}).Where("knowledge_base_id = ?", kbUUID).Count(&docCount)
		app.DB.Model(&models.KnowledgeChunk{}).Where("knowledge_base_id = ?", kbUUID).Count(&chunkCount)
		assert.Equal(t, int64(0), kbCount)
		assert.Equal(t, int64(0), srcCount)
		assert.Equal(t, int64(0), docCount)
		assert.Equal(t, int64(0), chunkCount)
	})
}

func TestApp_KnowledgeBase_UpdateEmbeddingLockedWithChunks(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := chatbotTestUserWithPerms(t, app, org.ID, "knowledge_bases:write")
	kb := createTestKB(t, app, org.ID, "Indexed KB")

	src := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Doc",
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusIndexed,
	}
	require.NoError(t, app.DB.Create(&src).Error)
	doc := models.KnowledgeDocument{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		Title:           "Doc",
		IsActive:        true,
	}
	require.NoError(t, app.DB.Create(&doc).Error)
	chunk := models.KnowledgeChunk{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src.ID,
		DocumentID:      doc.ID,
		ChunkIndex:      0,
		Content:         "Indexed paragraph.",
	}
	require.NoError(t, app.DB.Create(&chunk).Error)

	req := testutil.NewJSONRequest(t, map[string]any{
		"embedding_provider": models.KBEmbeddingProviderGoogle,
	})
	testutil.SetAuthContext(req, org.ID, admin.ID)
	testutil.SetPathParam(req, "id", kb.ID.String())
	require.NoError(t, app.UpdateKnowledgeBase(req))
	assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))
}

func TestApp_KnowledgeBase_AccessGrants(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := chatbotTestUserWithPerms(t, app, org.ID, "knowledge_bases:read", "knowledge_bases:write")
	kb := createTestKB(t, app, org.ID, "Shared KB")

	t.Run("rejects invalid module or duplicate target", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"grants": []map[string]any{
				{"module_key": "invalid_module", "permission": "query"},
			},
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UpdateKnowledgeBaseAccess(req))
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))

		req = testutil.NewJSONRequest(t, map[string]any{
			"grants": []map[string]any{
				{"module_key": "sales_agent", "agent_id": "smart-sales-assistant"},
				{"module_key": "sales_agent", "agent_id": "smart-sales-assistant"},
			},
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UpdateKnowledgeBaseAccess(req))
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("replaces and retrieves module and agent grants", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"grants": []map[string]any{
				{"module_key": "chatbot", "whatsapp_account": "Primary", "permission": "query"},
				{"module_key": "sales_agent", "agent_id": "smart-sales-assistant", "permission": "read"},
			},
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UpdateKnowledgeBaseAccess(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.GetKnowledgeBaseAccess(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Grants []models.KnowledgeBaseGrant `json:"grants"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Len(t, resp.Data.Grants, 2)
	})
}

func TestApp_KnowledgeBase_OrgIsolation(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org1 := testutil.CreateTestOrganization(t, app.DB)
	org2 := testutil.CreateTestOrganization(t, app.DB)
	user2 := chatbotTestUserWithPerms(t, app, org2.ID,
		"knowledge_bases:read", "knowledge_bases:write", "knowledge_bases:delete",
	)

	kb1 := createTestKB(t, app, org1.ID, "Org1 Secret KB")
	src1 := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org1.ID,
		KnowledgeBaseID: kb1.ID,
		Title:           "Org1 Secret Source",
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusIndexed,
	}
	require.NoError(t, app.DB.Create(&src1).Error)

	t.Run("org2 list does not include org1 knowledge base", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		require.NoError(t, app.ListKnowledgeBases(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				KnowledgeBases []handlers.KnowledgeBaseResponse `json:"knowledge_bases"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Empty(t, resp.Data.KnowledgeBases)
	})

	t.Run("org2 cannot access org1 knowledge base or source", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", kb1.ID.String())
		require.NoError(t, app.GetKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewJSONRequest(t, map[string]any{"name": "Hijacked"})
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", kb1.ID.String())
		require.NoError(t, app.UpdateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", kb1.ID.String())
		require.NoError(t, app.DeleteKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", kb1.ID.String())
		require.NoError(t, app.GetKnowledgeBaseAccess(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", kb1.ID.String())
		require.NoError(t, app.ListKnowledgeSources(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", src1.ID.String())
		require.NoError(t, app.GetKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org2.ID, user2.ID)
		testutil.SetPathParam(req, "id", src1.ID.String())
		require.NoError(t, app.DeleteKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})
}

func TestApp_KnowledgeBase_RequirePermissions(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	kb := createTestKB(t, app, org.ID, "Guarded KB")

	none := chatbotTestUserWithPerms(t, app, org.ID, "chatbot.ai:read")
	reader := chatbotTestUserWithPerms(t, app, org.ID, "knowledge_bases:read")
	writer := chatbotTestUserWithPerms(t, app, org.ID, "knowledge_bases:read", "knowledge_bases:write")

	t.Run("read endpoints reject user with only chatbot.ai:read", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, none.ID)
		require.NoError(t, app.ListKnowledgeBases(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, none.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.GetKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
	})

	t.Run("reader allowed on read endpoints", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, reader.ID)
		require.NoError(t, app.ListKnowledgeBases(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, reader.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.GetKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	})

	t.Run("reader cannot write or delete", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{"name": "New"})
		testutil.SetAuthContext(req, org.ID, reader.ID)
		require.NoError(t, app.CreateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))

		req = testutil.NewJSONRequest(t, map[string]any{"name": "Renamed"})
		testutil.SetAuthContext(req, org.ID, reader.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UpdateKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))

		req = testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, reader.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.DeleteKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
	})

	t.Run("writer cannot delete", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, writer.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.DeleteKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
	})
}

func TestApp_KnowledgeSource_ListGetDelete(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := chatbotTestUserWithPerms(t, app, org.ID,
		"knowledge_bases:read", "knowledge_bases:write", "knowledge_bases:delete",
	)
	kb := createTestKB(t, app, org.ID, "Source KB")

	src1 := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Return Policy",
		SourceType:      models.KBSourceTypeText,
		Status:          models.KBSourceStatusIndexed,
	}
	src2 := models.KnowledgeSource{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		Title:           "Shipping Guide",
		SourceType:      models.KBSourceTypeFile,
		FileName:        "shipping.pdf",
		Status:          models.KBSourceStatusFailed,
		ErrorMessage:    "corrupted PDF",
	}
	require.NoError(t, app.DB.Create(&src1).Error)
	require.NoError(t, app.DB.Create(&src2).Error)

	doc := models.KnowledgeDocument{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src1.ID,
		Title:           "Return Policy",
		IsActive:        true,
	}
	require.NoError(t, app.DB.Create(&doc).Error)
	require.NoError(t, app.DB.Create(&models.KnowledgeChunk{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src1.ID,
		DocumentID:      doc.ID,
		ChunkIndex:      0,
		Content:         "Returns are free within 30 days.",
	}).Error)
	require.NoError(t, app.DB.Create(&models.KnowledgeIngestionJob{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		KnowledgeBaseID: kb.ID,
		SourceID:        src1.ID,
		DocumentID:      &doc.ID,
		JobType:         models.KBJobTypeIngest,
		Status:          models.KBJobStatusCompleted,
	}).Error)

	t.Run("list sources supports filtering and chunk counts", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		req.RequestCtx.QueryArgs().Set("status", models.KBSourceStatusIndexed)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.ListKnowledgeSources(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Sources []models.KnowledgeSource `json:"sources"`
				Total   int64                    `json:"total"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, int64(1), resp.Data.Total)
		require.Len(t, resp.Data.Sources, 1)
		assert.Equal(t, src1.ID, resp.Data.Sources[0].ID)
		assert.Equal(t, int64(1), resp.Data.Sources[0].ChunksCount)
	})

	t.Run("get source returns latest job and chunk count", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", src1.ID.String())
		require.NoError(t, app.GetKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Source    models.KnowledgeSource        `json:"source"`
				LatestJob *models.KnowledgeIngestionJob `json:"latest_job"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, int64(1), resp.Data.Source.ChunksCount)
		require.NotNil(t, resp.Data.LatestJob)
		assert.Equal(t, models.KBJobStatusCompleted, resp.Data.LatestJob.Status)
	})

	t.Run("delete source cascades documents, chunks, and jobs", func(t *testing.T) {
		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", src1.ID.String())
		require.NoError(t, app.DeleteKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var srcCount, docCount, chunkCount, jobCount int64
		app.DB.Model(&models.KnowledgeSource{}).Where("id = ?", src1.ID).Count(&srcCount)
		app.DB.Model(&models.KnowledgeDocument{}).Where("source_id = ?", src1.ID).Count(&docCount)
		app.DB.Model(&models.KnowledgeChunk{}).Where("source_id = ?", src1.ID).Count(&chunkCount)
		app.DB.Model(&models.KnowledgeIngestionJob{}).Where("source_id = ?", src1.ID).Count(&jobCount)
		assert.Equal(t, int64(0), srcCount)
		assert.Equal(t, int64(0), docCount)
		assert.Equal(t, int64(0), chunkCount)
		assert.Equal(t, int64(0), jobCount)
	})
}

func TestApp_KnowledgeSource_IngestionRetryReindex(t *testing.T) {
	t.Parallel()

	spyQueue := &spyKnowledgeQueue{}
	app := newTestApp(t, func(a *handlers.App) {
		a.KnowledgeQueue = spyQueue
		a.Config.Storage.Type = "local"
		a.Config.Storage.LocalPath = t.TempDir()
	})

	org := testutil.CreateTestOrganization(t, app.DB)
	admin := chatbotTestUserWithPerms(t, app, org.ID,
		"knowledge_bases:read", "knowledge_bases:write", "knowledge_bases:delete",
	)
	kb := createTestKB(t, app, org.ID, "Ingest KB")

	t.Run("uploads markdown file and enqueues ingest job", func(t *testing.T) {
		req := newMultipartFileRequest(t, "file", "faq-guide.md", []byte("# Guide\nSupport hours 9-5."), map[string]string{
			"title": "Support Guide",
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UploadKnowledgeFileSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Source models.KnowledgeSource       `json:"source"`
				Job    models.KnowledgeIngestionJob `json:"job"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, "Support Guide", resp.Data.Source.Title)
		assert.Equal(t, models.KBSourceTypeFile, resp.Data.Source.SourceType)
		assert.Equal(t, models.KBSourceStatusPending, resp.Data.Source.Status)
		assert.Equal(t, models.KBJobStatusQueued, resp.Data.Job.Status)
		require.Len(t, spyQueue.jobs, 1)
		assert.Equal(t, resp.Data.Source.ID, spyQueue.jobs[0].SourceID)
	})

	t.Run("rejects spoofed PDF upload", func(t *testing.T) {
		req := newMultipartFileRequest(t, "file", "evil.pdf", []byte("not-a-pdf"), nil)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.UploadKnowledgeFileSource(req))
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	var faqSourceID string
	t.Run("creates FAQ source and queues ingestion", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"title":       "Billing FAQs",
			"source_type": "faq",
			"faqs": []map[string]string{
				{"question": "How do I cancel?", "answer": "Cancel anytime in Billing Settings."},
			},
		})
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.CreateKnowledgeTextSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Source models.KnowledgeSource `json:"source"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, models.KBSourceTypeFAQ, resp.Data.Source.SourceType)
		faqSourceID = resp.Data.Source.ID.String()
		require.Len(t, spyQueue.jobs, 2)
	})

	t.Run("retry failed source and reindex indexed source", func(t *testing.T) {
		srcUUID := uuid.MustParse(faqSourceID)
		require.NoError(t, app.DB.Model(&models.KnowledgeSource{}).
			Where("id = ?", srcUUID).
			Updates(map[string]any{"status": models.KBSourceStatusFailed, "error_message": "timeout"}).Error)

		req := testutil.NewRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", faqSourceID)
		require.NoError(t, app.RetryKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
		require.Len(t, spyQueue.jobs, 3)
		assert.Equal(t, 1, spyQueue.jobs[2].TargetVersion)

		// Mark indexed and test reindex increments TargetVersion
		require.NoError(t, app.DB.Model(&models.KnowledgeSource{}).
			Where("id = ?", srcUUID).
			Update("status", models.KBSourceStatusIndexed).Error)

		req = testutil.NewRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", faqSourceID)
		require.NoError(t, app.RetryKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))

		req = testutil.NewRequest(t)
		testutil.SetAuthContext(req, org.ID, admin.ID)
		testutil.SetPathParam(req, "id", faqSourceID)
		require.NoError(t, app.ReindexKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
		require.Len(t, spyQueue.jobs, 4)
		assert.Equal(t, models.KBJobTypeReindex, spyQueue.jobs[3].JobType)
		assert.Equal(t, 2, spyQueue.jobs[3].TargetVersion)
	})
}

func TestApp_KnowledgeBase_URLCrawlRecrawlAndTestSearch(t *testing.T) {
	t.Parallel()

	spyQueue := &spyKnowledgeQueue{}
	app := newTestApp(t, func(a *handlers.App) {
		a.KnowledgeQueue = spyQueue
	})

	org1 := testutil.CreateTestOrganization(t, app.DB)
	org2 := testutil.CreateTestOrganization(t, app.DB)
	admin1 := chatbotTestUserWithPerms(t, app, org1.ID,
		"knowledge_bases:read", "knowledge_bases:write", "knowledge_bases:delete",
	)
	admin2 := chatbotTestUserWithPerms(t, app, org2.ID, "knowledge_bases:read", "knowledge_bases:write")
	kb := createTestKB(t, app, org1.ID, "Web & Search KB")

	t.Run("rejects SSRF and invalid URLs", func(t *testing.T) {
		for _, bad := range []string{
			"http://127.0.0.1:8080/api",
			"http://169.254.169.254/latest/meta-data",
			"http://localhost/admin",
			"ftp://example.com/docs",
		} {
			req := testutil.NewJSONRequest(t, map[string]any{"url": bad})
			testutil.SetAuthContext(req, org1.ID, admin1.ID)
			testutil.SetPathParam(req, "id", kb.ID.String())
			require.NoError(t, app.CreateKnowledgeURLSource(req))
			assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req), "expected 400 for %s", bad)
		}
	})

	var urlSourceID string
	t.Run("creates URL source and triggers recrawl", func(t *testing.T) {
		req := testutil.NewJSONRequest(t, map[string]any{
			"url":       "https://docs.example.com/help",
			"title":     "Help Portal",
			"max_pages": 15,
			"max_depth": 2,
		})
		testutil.SetAuthContext(req, org1.ID, admin1.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.CreateKnowledgeURLSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data struct {
				Source models.KnowledgeSource `json:"source"`
			} `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		assert.Equal(t, models.KBSourceTypeURL, resp.Data.Source.SourceType)
		assert.Equal(t, "https://docs.example.com/help", resp.Data.Source.SourceURL)
		urlSourceID = resp.Data.Source.ID.String()
		require.Len(t, spyQueue.jobs, 1)

		// Trigger manual recrawl
		req = testutil.NewRequest(t)
		testutil.SetAuthContext(req, org1.ID, admin1.ID)
		testutil.SetPathParam(req, "id", urlSourceID)
		require.NoError(t, app.RecrawlKnowledgeSource(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
		require.Len(t, spyQueue.jobs, 2)
		assert.Equal(t, models.KBJobTypeRecrawl, spyQueue.jobs[1].JobType)
		assert.Equal(t, 2, spyQueue.jobs[1].TargetVersion)
	})

	t.Run("test-search returns FTS hits and enforces tenant isolation", func(t *testing.T) {
		srcUUID := uuid.MustParse(urlSourceID)
		require.NoError(t, app.DB.Model(&models.KnowledgeSource{}).
			Where("id = ?", srcUUID).
			Update("status", models.KBSourceStatusIndexed).Error)
		doc := models.KnowledgeDocument{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org1.ID,
			KnowledgeBaseID: kb.ID,
			SourceID:        srcUUID,
			Title:           "Help Portal",
			CanonicalURL:    "https://docs.example.com/help",
			Version:         1,
			IsActive:        true,
		}
		require.NoError(t, app.DB.Create(&doc).Error)
		require.NoError(t, app.DB.Create(&models.KnowledgeChunk{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org1.ID,
			KnowledgeBaseID: kb.ID,
			SourceID:        srcUUID,
			DocumentID:      doc.ID,
			Version:         1,
			ChunkIndex:      0,
			Heading:         "Shipping FAQ",
			Content:         "International shipping takes 5 business days via DHL Express.",
			TokenCount:      10,
		}).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"query": "DHL shipping",
			"top_k": 3,
		})
		testutil.SetAuthContext(req, org1.ID, admin1.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.TestSearchKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data knowledge.RetrieveResponse `json:"data"`
		}
		testutil.ParseJSONResponse(t, req, &resp)
		require.Len(t, resp.Data.Results, 1)
		assert.Contains(t, resp.Data.Results[0].Content, "DHL Express")
		assert.Equal(t, []string{urlSourceID}, resp.Data.SelectedSourceIDs)

		// Org2 cannot test-search Org1's KB
		req = testutil.NewJSONRequest(t, map[string]any{"query": "DHL shipping"})
		testutil.SetAuthContext(req, org2.ID, admin2.ID)
		testutil.SetPathParam(req, "id", kb.ID.String())
		require.NoError(t, app.TestSearchKnowledgeBase(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})
}
