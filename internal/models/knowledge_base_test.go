package models_test

import (
	"testing"

	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveEmbeddingSpec(t *testing.T) {
	cases := []struct {
		name         string
		provider     string
		model        string
		wantProvider string
		wantModel    string
		wantDim      int
		wantErr      bool
	}{
		{"empty defaults to auto", "", "", models.KBEmbeddingProviderAuto, "", 0, false},
		{"explicit auto", "AUTO", "ignored", models.KBEmbeddingProviderAuto, "", 0, false},
		{"fts only", "fts_only", "", models.KBEmbeddingProviderFTSOnly, "", 0, false},
		{"openai default model", "openai", "", models.KBEmbeddingProviderOpenAI, "text-embedding-3-small", 1536, false},
		{"openai large", "openai", "text-embedding-3-large", models.KBEmbeddingProviderOpenAI, "text-embedding-3-large", 3072, false},
		{"google default model", "google", "", models.KBEmbeddingProviderGoogle, "text-embedding-004", 768, false},
		{"google gemini embedding", "google", "gemini-embedding-001", models.KBEmbeddingProviderGoogle, "gemini-embedding-001", 768, false},
		{"unsupported provider", "anthropic", "", "", "", 0, true},
		{"unsupported openai model", "openai", "gpt-4o", "", "", 0, true},
		{"unsupported google model", "google", "gemini-2.0-flash", "", "", 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, m, dim, err := models.ResolveEmbeddingSpec(tc.provider, tc.model)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantProvider, p)
			assert.Equal(t, tc.wantModel, m)
			assert.Equal(t, tc.wantDim, dim)
		})
	}
}

func TestValidateKBChunking(t *testing.T) {
	require.NoError(t, models.ValidateKBChunking(800, 120, 5))
	require.NoError(t, models.ValidateKBChunking(200, 0, 1))
	require.NoError(t, models.ValidateKBChunking(4000, 800, 20))

	assert.Error(t, models.ValidateKBChunking(100, 10, 5))
	assert.Error(t, models.ValidateKBChunking(5000, 100, 5))
	assert.Error(t, models.ValidateKBChunking(800, -1, 5))
	assert.Error(t, models.ValidateKBChunking(500, 500, 5))
	assert.Error(t, models.ValidateKBChunking(2000, 900, 5))
	assert.Error(t, models.ValidateKBChunking(800, 120, 0))
	assert.Error(t, models.ValidateKBChunking(800, 120, 25))
}

func TestKBValidators(t *testing.T) {
	assert.True(t, models.IsValidKBStatus(models.KBStatusActive))
	assert.True(t, models.IsValidKBStatus(models.KBStatusPaused))
	assert.True(t, models.IsValidKBStatus(models.KBStatusArchived))
	assert.False(t, models.IsValidKBStatus("unknown"))

	assert.True(t, models.IsValidKBModuleKey(models.KBModuleChatbot))
	assert.True(t, models.IsValidKBModuleKey(models.KBModuleSalesAgent))
	assert.True(t, models.IsValidKBModuleKey(models.KBModuleSupportAgent))
	assert.False(t, models.IsValidKBModuleKey("campaigns"))

	assert.True(t, models.IsValidKBGrantPermission(models.KBGrantRead))
	assert.True(t, models.IsValidKBGrantPermission(models.KBGrantQuery))
	assert.False(t, models.IsValidKBGrantPermission("admin"))
}
