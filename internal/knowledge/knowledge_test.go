package knowledge_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildTestDOCX(t *testing.T, paragraphs []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	require.NoError(t, err)

	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	body.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, p := range paragraphs {
		body.WriteString("<w:p><w:r><w:t>")
		body.WriteString(p)
		body.WriteString("</w:t></w:r></w:p>")
	}
	body.WriteString(`</w:body></w:document>`)

	_, err = w.Write([]byte(body.String()))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func buildMinimalPDF(t *testing.T, text string) []byte {
	t.Helper()
	stream := fmt.Sprintf("BT\n/F1 12 Tf\n72 720 Td\n(%s) Tj\nET\n", text)
	var objs []string
	objs = append(objs, "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	objs = append(objs, "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	objs = append(objs, "3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	objs = append(objs, fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream))
	objs = append(objs, "5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, obj := range objs {
		offsets[i+1] = out.Len()
		out.WriteString(obj)
	}
	xrefOffset := out.Len()
	out.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1))
	for i := 1; i <= len(objs); i++ {
		out.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	out.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefOffset))
	return out.Bytes()
}

func TestValidateSourceFile(t *testing.T) {
	docxBytes := buildTestDOCX(t, []string{"Hello DOCX"})
	pdfBytes := buildMinimalPDF(t, "Hello PDF")

	ext, mime, err := knowledge.ValidateSourceFile("guide.md", "text/markdown", []byte("# Heading\nBody"))
	require.NoError(t, err)
	assert.Equal(t, ".md", ext)
	assert.Contains(t, mime, "text/markdown")

	ext, _, err = knowledge.ValidateSourceFile("contract.docx", "", docxBytes)
	require.NoError(t, err)
	assert.Equal(t, ".docx", ext)

	ext, _, err = knowledge.ValidateSourceFile("manual.pdf", "", pdfBytes)
	require.NoError(t, err)
	assert.Equal(t, ".pdf", ext)

	// Rejects spoofed PDF
	_, _, err = knowledge.ValidateSourceFile("fake.pdf", "application/pdf", []byte("not a pdf"))
	require.Error(t, err)

	// Rejects binary inside TXT
	_, _, err = knowledge.ValidateSourceFile("bin.txt", "text/plain", []byte{0x00, 0x01, 0x02})
	require.Error(t, err)

	// Rejects unsupported extension
	_, _, err = knowledge.ValidateSourceFile("script.exe", "", []byte("MZ"))
	require.Error(t, err)

	// Rejects empty
	_, _, err = knowledge.ValidateSourceFile("empty.txt", "", nil)
	require.Error(t, err)
}

func TestExtractFileSections(t *testing.T) {
	t.Run("markdown splits by heading", func(t *testing.T) {
		md := "# Intro\nWelcome to WhatsMate.\n\n## Shipping\nOrders ship in 2 days."
		secs, err := knowledge.ExtractFileSections(".md", "Guide", []byte(md))
		require.NoError(t, err)
		require.Len(t, secs, 2)
		assert.Equal(t, "Intro", secs[0].Heading)
		assert.Contains(t, secs[0].Content, "Welcome")
		assert.Equal(t, "Shipping", secs[1].Heading)
	})

	t.Run("csv preserves column names", func(t *testing.T) {
		csvData := "SKU,Name,Price\nWM-1,Earbuds,79\nWM-2,Watch,149\n"
		secs, err := knowledge.ExtractFileSections(".csv", "Catalog", []byte(csvData))
		require.NoError(t, err)
		require.Len(t, secs, 1)
		assert.Contains(t, secs[0].Content, "SKU: WM-1 | Name: Earbuds | Price: 79")
	})

	t.Run("docx extracts paragraphs", func(t *testing.T) {
		docx := buildTestDOCX(t, []string{"Return Policy", "Items can be returned within 30 days."})
		secs, err := knowledge.ExtractFileSections(".docx", "Policy", docx)
		require.NoError(t, err)
		require.Len(t, secs, 1)
		assert.Contains(t, secs[0].Content, "Return Policy")
		assert.Contains(t, secs[0].Content, "30 days")
	})

	t.Run("pdf extracts plain text", func(t *testing.T) {
		pdfBytes := buildMinimalPDF(t, "Warranty covers 12 months")
		secs, err := knowledge.ExtractFileSections(".pdf", "Warranty", pdfBytes)
		require.NoError(t, err)
		require.Len(t, secs, 1)
		assert.Contains(t, secs[0].Content, "Warranty covers 12 months")
	})
}

func TestExtractManualAndChunkSections(t *testing.T) {
	faqJSON := `[{"question":"What is the refund window?","answer":"30 days from delivery."},{"question":"Do you ship globally?","answer":"Yes, to 40+ countries."}]`
	secs, err := knowledge.ExtractManualSections("Store FAQ", models.KBSourceTypeFAQ, faqJSON)
	require.NoError(t, err)
	require.Len(t, secs, 2)
	assert.True(t, secs[0].Atomic)

	chunks := knowledge.ChunkSections(secs, 800, 120)
	require.Len(t, chunks, 2)
	assert.Contains(t, chunks[0].Content, "Q: What is the refund window?")
	assert.Contains(t, chunks[0].Content, "A: 30 days from delivery.")

	longText := strings.Repeat("WhatsMate enables reliable WhatsApp Business messaging and automation. ", 30)
	longChunks := knowledge.ChunkSections([]knowledge.ExtractedSection{{
		Heading: "Overview",
		Content: longText,
	}}, 250, 50)
	require.Greater(t, len(longChunks), 2)
	for i, c := range longChunks {
		assert.Equal(t, i, c.ChunkIndex)
		assert.Equal(t, "Overview", c.Heading)
		assert.LessOrEqual(t, len([]rune(c.Content)), 250)
		assert.Greater(t, c.TokenCount, 0)
	}
}

func TestFileStore_LocalSaveReadDeleteAndTraversal(t *testing.T) {
	dir := t.TempDir()
	store := knowledge.NewFileStore(&config.StorageConfig{
		Type:      "local",
		LocalPath: dir,
	}, nil)

	ctx := context.Background()
	key := knowledge.BuildStorageKey(uuid.New(), uuid.New(), knowledge.SanitizeFilename("../evil name?.txt"))
	require.NoError(t, store.Save(ctx, key, "text/plain", []byte("hello kb")))

	got, err := store.Read(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, []byte("hello kb"), got)

	require.NoError(t, store.Delete(ctx, key))
	_, err = store.Read(ctx, key)
	require.Error(t, err)

	// Path traversal rejected
	err = store.Save(ctx, "../../etc/passwd", "text/plain", []byte("bad"))
	require.Error(t, err)
}

func TestEmbeddersAndResolveOrgEmbedder(t *testing.T) {
	t.Run("OpenAI embedder", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"index": 0, "embedding": []float32{0.1, 0.2, 0.3}},
					{"index": 1, "embedding": []float32{0.4, 0.5, 0.6}},
				},
			})
		}))
		defer srv.Close()

		e := &knowledge.OpenAIEmbedder{
			APIKey:     "test-key",
			ModelName:  "text-embedding-3-small",
			Dim:        3,
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		}
		vecs, err := e.Embed(context.Background(), []string{"one", "two"})
		require.NoError(t, err)
		require.Len(t, vecs, 2)
		assert.Equal(t, "[0.100000,0.200000,0.300000]", knowledge.FormatVectorLiteral(vecs[0]))
	})

	t.Run("Google embedder", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": []map[string]any{
					{"values": []float32{0.25, 0.75}},
				},
			})
		}))
		defer srv.Close()

		e := &knowledge.GoogleEmbedder{
			APIKey:     "g-key",
			ModelName:  "text-embedding-004",
			Dim:        2,
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		}
		vecs, err := e.Embed(context.Background(), []string{"hello"})
		require.NoError(t, err)
		require.Len(t, vecs, 1)
		assert.InDelta(t, 0.25, vecs[0][0], 0.001)
	})

	t.Run("ResolveOrgEmbedder handles Anthropic FTS fallback", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		org := testutil.CreateTestOrganization(t, db)
		require.NoError(t, db.Create(&models.ChatbotSettings{
			BaseModel:      models.BaseModel{ID: uuid.New()},
			OrganizationID: org.ID,
			AI: models.AIConfig{
				Enabled:  true,
				Provider: models.AIProviderAnthropic,
				APIKey:   "sk-ant-123",
			},
		}).Error)

		kb := &models.KnowledgeBase{
			OrganizationID:    org.ID,
			EmbeddingProvider: models.KBEmbeddingProviderAuto,
		}
		embedder, err := knowledge.ResolveOrgEmbedder(db, http.DefaultClient, org.ID, kb)
		require.NoError(t, err)
		assert.Nil(t, embedder)
	})
}
