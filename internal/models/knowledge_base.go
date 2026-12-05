package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Knowledge Base status values.
const (
	KBStatusActive   = "active"
	KBStatusPaused   = "paused"
	KBStatusArchived = "archived"
)

// Embedding provider values supported by Knowledge Bases.
const (
	KBEmbeddingProviderAuto    = "auto"
	KBEmbeddingProviderOpenAI  = "openai"
	KBEmbeddingProviderGoogle  = "google"
	KBEmbeddingProviderFTSOnly = "fts_only"
)

// Default embedding models and dimensions.
const (
	DefaultOpenAIEmbeddingModel = "text-embedding-3-small"
	DefaultOpenAIEmbeddingDim   = 1536
	DefaultGoogleEmbeddingModel = "text-embedding-004"
	DefaultGoogleEmbeddingDim   = 768
)

// Chunking & retrieval defaults and bounds.
const (
	DefaultKBChunkSize    = 800
	DefaultKBChunkOverlap = 120
	DefaultKBTopK         = 5

	MinKBChunkSize    = 200
	MaxKBChunkSize    = 4000
	MaxKBChunkOverlap = 800
	MinKBTopK         = 1
	MaxKBTopK         = 20
)

// KnowledgeSourceType values.
const (
	KBSourceTypeFile = "file"
	KBSourceTypeText = "text"
	KBSourceTypeFAQ  = "faq"
	KBSourceTypeURL  = "url"
)

// KnowledgeSourceStatus values.
const (
	KBSourceStatusPending    = "pending"
	KBSourceStatusProcessing = "processing"
	KBSourceStatusIndexed    = "indexed"
	KBSourceStatusFailed     = "failed"
)

// KnowledgeDocument extraction statuses.
const (
	KBDocStatusPending   = "pending"
	KBDocStatusExtracted = "extracted"
	KBDocStatusIndexed   = "indexed"
	KBDocStatusFailed    = "failed"
)

// KnowledgeIngestionJob types & statuses.
const (
	KBJobTypeIngest  = "ingest"
	KBJobTypeReindex = "reindex"
	KBJobTypeRecrawl = "recrawl"

	KBJobStatusQueued    = "queued"
	KBJobStatusRunning   = "running"
	KBJobStatusCompleted = "completed"
	KBJobStatusFailed    = "failed"
)

// KnowledgeBaseGrant module keys & permissions.
const (
	KBModuleChatbot      = "chatbot"
	KBModuleSalesAgent   = "sales_agent"
	KBModuleSupportAgent = "support_agent"

	KBGrantRead  = "read"
	KBGrantQuery = "query"
)

// ResolveEmbeddingSpec normalizes the embedding provider/model and returns the
// vector dimension (0 when using auto or fts_only).
func ResolveEmbeddingSpec(provider, model string) (string, string, int, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" {
		p = KBEmbeddingProviderAuto
	}
	m := strings.TrimSpace(model)

	switch p {
	case KBEmbeddingProviderAuto:
		return KBEmbeddingProviderAuto, "", 0, nil
	case KBEmbeddingProviderFTSOnly:
		return KBEmbeddingProviderFTSOnly, "", 0, nil
	case KBEmbeddingProviderOpenAI:
		if m == "" {
			m = DefaultOpenAIEmbeddingModel
		}
		switch m {
		case "text-embedding-3-small", "text-embedding-ada-002":
			return p, m, 1536, nil
		case "text-embedding-3-large":
			return p, m, 3072, nil
		default:
			return "", "", 0, fmt.Errorf("unsupported OpenAI embedding model %q", m)
		}
	case KBEmbeddingProviderGoogle:
		if m == "" {
			m = DefaultGoogleEmbeddingModel
		}
		switch m {
		case "text-embedding-004", "gemini-embedding-001":
			return p, m, 768, nil
		default:
			return "", "", 0, fmt.Errorf("unsupported Google embedding model %q", m)
		}
	default:
		return "", "", 0, fmt.Errorf("unsupported embedding_provider %q", provider)
	}
}

// ValidateKBChunking checks chunk size, overlap, and top-k bounds.
func ValidateKBChunking(chunkSize, chunkOverlap, topK int) error {
	if chunkSize < MinKBChunkSize || chunkSize > MaxKBChunkSize {
		return fmt.Errorf("chunk_size must be between %d and %d", MinKBChunkSize, MaxKBChunkSize)
	}
	if chunkOverlap < 0 || chunkOverlap > MaxKBChunkOverlap || chunkOverlap >= chunkSize {
		return fmt.Errorf("chunk_overlap must be between 0 and min(%d, chunk_size - 1)", MaxKBChunkOverlap)
	}
	if topK < MinKBTopK || topK > MaxKBTopK {
		return fmt.Errorf("top_k must be between %d and %d", MinKBTopK, MaxKBTopK)
	}
	return nil
}

// IsValidKBStatus reports whether s is a valid KnowledgeBase status.
func IsValidKBStatus(s string) bool {
	return s == KBStatusActive || s == KBStatusPaused || s == KBStatusArchived
}

// IsValidKBModuleKey reports whether m is a recognized module key.
func IsValidKBModuleKey(m string) bool {
	return m == KBModuleChatbot || m == KBModuleSalesAgent || m == KBModuleSupportAgent
}

// IsValidKBGrantPermission reports whether p is a valid KnowledgeBaseGrant permission.
func IsValidKBGrantPermission(p string) bool {
	return p == KBGrantRead || p == KBGrantQuery
}

// KnowledgeBase is an independent, tenant-scoped repository of indexed knowledge
// shared across authorized WhatsMate modules and AI agents.
type KnowledgeBase struct {
	BaseModel
	OrganizationID    uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	Name              string     `gorm:"size:255;not null" json:"name"`
	Description       string     `gorm:"type:text" json:"description"`
	Status            string     `gorm:"size:32;default:'active';index;not null" json:"status"`
	EmbeddingProvider string     `gorm:"size:32;default:'auto';not null" json:"embedding_provider"`
	EmbeddingModel    string     `gorm:"size:100;default:''" json:"embedding_model"`
	EmbeddingDim      int        `gorm:"default:0;not null" json:"embedding_dim"`
	ChunkSize         int        `gorm:"default:800;not null" json:"chunk_size"`
	ChunkOverlap      int        `gorm:"default:120;not null" json:"chunk_overlap"`
	TopK              int        `gorm:"default:5;not null" json:"top_k"`
	CreatedByID       *uuid.UUID `gorm:"type:uuid" json:"created_by_id,omitempty"`
	UpdatedByID       *uuid.UUID `gorm:"type:uuid" json:"updated_by_id,omitempty"`

	// Aggregated counts populated in API responses
	SourcesCount   int64 `gorm:"-" json:"sources_count"`
	DocumentsCount int64 `gorm:"-" json:"documents_count"`
	ChunksCount    int64 `gorm:"-" json:"chunks_count"`

	// Relations
	Organization *Organization `gorm:"foreignKey:OrganizationID" json:"organization,omitempty"`
	CreatedBy    *User         `gorm:"foreignKey:CreatedByID" json:"created_by,omitempty"`
	UpdatedBy    *User         `gorm:"foreignKey:UpdatedByID" json:"updated_by,omitempty"`
}

func (KnowledgeBase) TableName() string {
	return "knowledge_bases"
}

// KnowledgeSource represents a tenant-submitted source (file, text, FAQ, or public URL).
type KnowledgeSource struct {
	BaseModel
	OrganizationID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	KnowledgeBaseID uuid.UUID  `gorm:"type:uuid;index;not null" json:"knowledge_base_id"`
	Title           string     `gorm:"size:255;not null" json:"title"`
	SourceType      string     `gorm:"size:32;index;not null" json:"source_type"`
	Status          string     `gorm:"size:32;default:'pending';index;not null" json:"status"`
	ErrorMessage    string     `gorm:"type:text" json:"error_message"`
	FileName        string     `gorm:"size:255" json:"file_name,omitempty"`
	MimeType        string     `gorm:"size:128" json:"mime_type,omitempty"`
	FileSize        int64      `gorm:"default:0" json:"file_size"`
	StorageKey      string     `gorm:"size:500" json:"-"`
	SourceURL       string     `gorm:"size:1000" json:"source_url,omitempty"`
	RawContent      string     `gorm:"type:text" json:"raw_content,omitempty"`
	ContentHash     string     `gorm:"size:64;index" json:"content_hash,omitempty"`
	CrawlConfig     JSONB      `gorm:"type:jsonb;default:'{}'" json:"crawl_config,omitempty"`
	Metadata        JSONB      `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
	ActiveVersion   int        `gorm:"default:1;not null" json:"active_version"`
	LastIndexedAt   *time.Time `json:"last_indexed_at,omitempty"`
	CreatedByID     *uuid.UUID `gorm:"type:uuid" json:"created_by_id,omitempty"`
	UpdatedByID     *uuid.UUID `gorm:"type:uuid" json:"updated_by_id,omitempty"`

	// Aggregated count populated in API responses
	ChunksCount int64 `gorm:"-" json:"chunks_count"`

	// Relations
	KnowledgeBase *KnowledgeBase `gorm:"foreignKey:KnowledgeBaseID" json:"knowledge_base,omitempty"`
}

func (KnowledgeSource) TableName() string {
	return "knowledge_sources"
}

// KnowledgeDocument represents a single extracted document/page belonging to a KnowledgeSource.
type KnowledgeDocument struct {
	BaseModel
	OrganizationID   uuid.UUID `gorm:"type:uuid;index;not null" json:"organization_id"`
	KnowledgeBaseID  uuid.UUID `gorm:"type:uuid;index;not null" json:"knowledge_base_id"`
	SourceID         uuid.UUID `gorm:"type:uuid;index;not null" json:"source_id"`
	Title            string    `gorm:"size:500;not null" json:"title"`
	CanonicalURL     string    `gorm:"size:1000" json:"canonical_url,omitempty"`
	ContentHash      string    `gorm:"size:64;index" json:"content_hash,omitempty"`
	Version          int       `gorm:"default:1;not null" json:"version"`
	IsActive         bool      `gorm:"default:false;index;not null" json:"is_active"`
	ExtractionStatus string    `gorm:"size:32;default:'pending';not null" json:"extraction_status"`
	ErrorMessage     string    `gorm:"type:text" json:"error_message,omitempty"`
	ChunkCount       int       `gorm:"default:0;not null" json:"chunk_count"`
	Metadata         JSONB     `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
}

func (KnowledgeDocument) TableName() string {
	return "knowledge_documents"
}

// KnowledgeChunk stores an indexed chunk of a KnowledgeDocument.
// The PostgreSQL `search_vector` (generated tsvector) and `embedding` (pgvector)
// columns are added and indexed via explicit SQL in database migrations so GORM
// AutoMigrate remains portable.
type KnowledgeChunk struct {
	BaseModel
	OrganizationID    uuid.UUID `gorm:"type:uuid;index;not null" json:"organization_id"`
	KnowledgeBaseID   uuid.UUID `gorm:"type:uuid;index;not null" json:"knowledge_base_id"`
	SourceID          uuid.UUID `gorm:"type:uuid;index;not null" json:"source_id"`
	DocumentID        uuid.UUID `gorm:"type:uuid;index;not null" json:"document_id"`
	Version           int       `gorm:"default:1;not null" json:"version"`
	ChunkIndex        int       `gorm:"not null" json:"chunk_index"`
	Heading           string    `gorm:"size:500" json:"heading,omitempty"`
	Content           string    `gorm:"type:text;not null" json:"content"`
	TokenCount        int       `gorm:"default:0;not null" json:"token_count"`
	EmbeddingProvider string    `gorm:"size:32" json:"embedding_provider,omitempty"`
	EmbeddingModel    string    `gorm:"size:100" json:"embedding_model,omitempty"`
	EmbeddingDim      int       `gorm:"default:0;not null" json:"embedding_dim"`
	Metadata          JSONB     `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
}

func (KnowledgeChunk) TableName() string {
	return "knowledge_chunks"
}

// KnowledgeBaseGrant authorizes a WhatsMate module (and optional agent/account)
// to read/query a tenant-scoped KnowledgeBase.
type KnowledgeBaseGrant struct {
	BaseModel
	OrganizationID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	KnowledgeBaseID uuid.UUID  `gorm:"type:uuid;index;not null" json:"knowledge_base_id"`
	ModuleKey       string     `gorm:"size:64;not null" json:"module_key"`
	AgentID         string     `gorm:"size:128;default:'';not null" json:"agent_id"`
	WhatsAppAccount string     `gorm:"size:100;default:'';not null" json:"whatsapp_account"`
	Permission      string     `gorm:"size:32;default:'query';not null" json:"permission"`
	Enabled         bool       `gorm:"default:true;not null" json:"enabled"`
	CreatedByID     *uuid.UUID `gorm:"type:uuid" json:"created_by_id,omitempty"`
}

func (KnowledgeBaseGrant) TableName() string {
	return "knowledge_base_grants"
}

// KnowledgeIngestionJob tracks durable background processing state for source
// extraction, chunking, embedding, and indexing.
type KnowledgeIngestionJob struct {
	BaseModel
	OrganizationID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	KnowledgeBaseID uuid.UUID  `gorm:"type:uuid;index;not null" json:"knowledge_base_id"`
	SourceID        uuid.UUID  `gorm:"type:uuid;index;not null" json:"source_id"`
	DocumentID      *uuid.UUID `gorm:"type:uuid;index" json:"document_id,omitempty"`
	JobType         string     `gorm:"size:32;not null" json:"job_type"`
	Status          string     `gorm:"size:32;default:'queued';index;not null" json:"status"`
	TargetVersion   int        `gorm:"default:1;not null" json:"target_version"`
	Attempts        int        `gorm:"default:0;not null" json:"attempts"`
	MaxAttempts     int        `gorm:"default:3;not null" json:"max_attempts"`
	ErrorMessage    string     `gorm:"type:text" json:"error_message,omitempty"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

func (KnowledgeIngestionJob) TableName() string {
	return "knowledge_ingestion_jobs"
}
