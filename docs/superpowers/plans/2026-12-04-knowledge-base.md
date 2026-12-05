# WhatsMate Knowledge Base Implementation Plan

**Scope:** Independent, tenant-scoped Knowledge Base (RAG) module  
**Status:** Completed (Phases 1–10 implemented and verified)  
**Target Stack:** Go 1.26 (`CGO_ENABLED=0`), Fastglue, GORM, PostgreSQL 17 + `pgvector`, Redis Streams, Vue 3 + Oat UI

---

## 1. Objective & Non-Negotiable Decisions

Build **Knowledge Base** as a first-class, independent shared WhatsMate module reusable by the existing chatbot, chatbot flow `ai_response` nodes, future AI Sales Agent, and future AI modules.

- **Preserve `AIContext` intact:** Do not migrate, rename, or alter `ai_contexts` (`internal/models/chatbot.go`), its CRUD handlers (`internal/handlers/chatbot.go`), its 6-hour Redis cache (`internal/handlers/cache.go`), or its runtime behavior.
- **Separate backend concepts, unified UX:** Keep Knowledge Bases (documents, FAQs, crawled pages, chunked hybrid retrieval) separate from AI Contexts (static prompt snippets and dynamic API lookups), and present both under **Knowledge & Data Sources** in frontend navigation.
- **Asynchronous ingestion only:** Never extract files, crawl URLs, or compute embeddings inside HTTP upload requests or WhatsApp webhook handlers.
- **Separate Redis stream:** Use a dedicated stream (`whatomate:knowledge`) and consumer group rather than mixing Knowledge Base jobs into `whatomate:campaigns` (`internal/queue/redis.go`).
- **Strict tenant isolation:** Enforce `organization_id` in every API handler, background job, SQL query, and retrieval call.
- **Pure-Go (`CGO_ENABLED=0`) builds:** Avoid CGO dependencies across PDF/DOCX extraction and pgvector queries so `docker/Dockerfile` builds cleanly.

---

## 2. Schema, Embedding Defaults & API Adjustments

### 2.1 Database & Vector Storage (`pgvector/pgvector:pg17`)
- Switch `docker/docker-compose.yml` `db` service from `postgres:17-alpine` to `pgvector/pgvector:pg17` (compatible PG 17 data directory format for existing `docker_postgres-data` volumes).
- Enable `CREATE EXTENSION IF NOT EXISTS vector` during startup migrations (`internal/database/postgres.go`) and test DB setup (`test/testutil/db.go`).
- Manage `knowledge_chunks.search_vector` (`tsvector GENERATED ALWAYS AS (to_tsvector('english', coalesce(content, ''))) STORED`) and `knowledge_chunks.embedding` (`vector`) via idempotent `ALTER TABLE` + index SQL in `getIndexes()` so GORM `AutoMigrate` never breaks across environments.
- Index `search_vector` with `GIN`, and index `embedding` with partial HNSW cosine indexes per dimension (`1536` for OpenAI, `768` for Google):
  - `idx_knowledge_chunks_embedding_1536 ON knowledge_chunks USING hnsw ((embedding::vector(1536)) vector_cosine_ops) WHERE embedding_dim = 1536 AND deleted_at IS NULL`
  - `idx_knowledge_chunks_embedding_768 ON knowledge_chunks USING hnsw ((embedding::vector(768)) vector_cosine_ops) WHERE embedding_dim = 768 AND deleted_at IS NULL`

### 2.2 Embedding Provider Defaults & Compatibility
- Supported `embedding_provider` values on `KnowledgeBase`:
  - `auto` (default): resolves from the org's `ChatbotSettings.AI` provider when it supports embeddings (`openai` -> `text-embedding-3-small`, 1536 dims; `google` -> `text-embedding-004`, 768 dims). If the org uses `anthropic` (which has no native embeddings API) or AI is unconfigured, `auto` degrades gracefully to `fts_only` (`embedding_dim = 0`).
  - `openai`: default model `text-embedding-3-small` (`embedding_dim = 1536`).
  - `google`: default model `text-embedding-004` (`embedding_dim = 768`).
  - `fts_only`: PostgreSQL full-text search only (`embedding_dim = 0`).
- Store `embedding_provider`, `embedding_model`, and `embedding_dim` on both `KnowledgeBase` and `KnowledgeChunk` so retrieval never compares vectors from incompatible models or dimensions.
- Chunking defaults on `KnowledgeBase`: `chunk_size = 800` (allowed `200..4000`), `chunk_overlap = 120` (allowed `0..800` and `< chunk_size`), `top_k = 5` (allowed `1..20`).

### 2.3 Data Model (`internal/models/knowledge_base.go`)
All models embed `models.BaseModel` (`UUID`, `CreatedAt`, `UpdatedAt`, `DeletedAt`) and carry `OrganizationID`:
1. `KnowledgeBase` (`knowledge_bases`): `name`, `description`, `status` (`active|paused|archived`), `embedding_provider`, `embedding_model`, `embedding_dim`, `chunk_size`, `chunk_overlap`, `top_k`, `created_by_id`, `updated_by_id`, plus computed `sources_count`, `documents_count`, `chunks_count`.
2. `KnowledgeSource` (`knowledge_sources`): `knowledge_base_id`, `title`, `source_type` (`file|text|faq|url`), `status` (`pending|processing|indexed|failed`), `error_message`, `file_name`, `mime_type`, `file_size`, `storage_key`, `source_url`, `raw_content`, `content_hash`, `crawl_config` (`JSONB`), `metadata` (`JSONB`), `active_version`, `last_indexed_at`, `created_by_id`, `updated_by_id`.
3. `KnowledgeDocument` (`knowledge_documents`): `knowledge_base_id`, `source_id`, `title`, `canonical_url`, `content_hash`, `version`, `is_active`, `extraction_status` (`pending|extracted|indexed|failed`), `error_message`, `chunk_count`, `metadata` (`JSONB`).
4. `KnowledgeChunk` (`knowledge_chunks`): `knowledge_base_id`, `source_id`, `document_id`, `version`, `chunk_index`, `heading`, `content`, `token_count`, `embedding_provider`, `embedding_model`, `embedding_dim`, `metadata` (`JSONB`), plus DB-managed `search_vector` and `embedding`.
5. `KnowledgeBaseGrant` (`knowledge_base_grants`): `knowledge_base_id`, `module_key` (`chatbot|sales_agent|support_agent`), `agent_id` (`varchar(128)`, supporting Studio string IDs and future UUIDs), `whats_app_account` (`varchar(100)`), `permission` (`read|query`), `enabled`, `created_by_id`.
6. `KnowledgeIngestionJob` (`knowledge_ingestion_jobs`): `knowledge_base_id`, `source_id`, `document_id`, `job_type` (`ingest|reindex|recrawl`), `status` (`queued|running|completed|failed`), `target_version`, `attempts`, `max_attempts`, `error_message`, `started_at`, `completed_at`.

### 2.4 API Contract (Fastglue `{id}` + `PUT` conventions)
Dedicated permission resource `knowledge_bases` (`read`, `write`, `delete`), seeded to `admin` and `manager` system roles:

```text
# Phase 1–2 (CRUD, Grants, Source Management Basics)
GET    /api/knowledge-bases
POST   /api/knowledge-bases
GET    /api/knowledge-bases/{id}
PUT    /api/knowledge-bases/{id}
DELETE /api/knowledge-bases/{id}

GET    /api/knowledge-bases/{id}/access
PUT    /api/knowledge-bases/{id}/access

GET    /api/knowledge-bases/{id}/sources
GET    /api/knowledge-sources/{id}
DELETE /api/knowledge-sources/{id}

# Phase 3–8 (Ingestion, Re-index/Crawl, Hybrid Retrieval Playground)
POST   /api/knowledge-bases/{id}/sources/files
POST   /api/knowledge-bases/{id}/sources/text
POST   /api/knowledge-bases/{id}/sources/urls
POST   /api/knowledge-sources/{id}/retry
POST   /api/knowledge-sources/{id}/reindex
POST   /api/knowledge-sources/{id}/recrawl
POST   /api/knowledge-bases/{id}/test-search
```

---

## 3. Phased Delivery Checklist

- [x] **Phase 1 — Database foundation:** Update `docker/docker-compose.yml` to `pgvector/pgvector:pg17`; create `internal/models/knowledge_base.go`; register models, `vector` extension, generated `tsvector`, `embedding vector`, and indexes in `internal/database/postgres.go` and `test/testutil/db.go`.
- [x] **Phase 2 — Permissions, Knowledge Base CRUD & Access Grants:** Add `ResourceKnowledgeBases` (`read|write|delete`) in `internal/models/roles.go` and backfill to existing system `admin`/`manager` roles; implement `internal/handlers/knowledge_base.go`; wire routes in `cmd/whatomate/main.go`; add `internal/models/knowledge_base_test.go` and `internal/handlers/knowledge_base_test.go` (CRUD, validation, org isolation, permissions, audit logs).
- [x] **Phase 3 — File & manual content ingestion:** Validate extensions/MIME/sizes; store files via local storage or `internal/storage/s3.go`; extract PDF, DOCX, TXT, Markdown, CSV, and manual text/FAQ entries (`internal/knowledge/extractor.go`).
- [x] **Phase 4 — Dedicated Redis Streams worker:** Add `whatomate:knowledge` stream/consumer group in `internal/queue/`; handle `KnowledgeIngestionJob` retries, idempotency, atomic version activation, and graceful shutdown in `internal/worker/`.
- [x] **Phase 5 — Chunking, embeddings & indexing:** Implement deterministic chunking (`internal/knowledge/chunker.go`), OpenAI/Google embedding adapters (`internal/knowledge/embeddings.go`), and transactional chunk + vector + FTS writes.
- [x] **Phase 6 — Hybrid retrieval service & test-search:** Implement `internal/knowledge/retriever.go` (`vector_search.go`, `keyword_search.go`, `ranker.go` with RRF), enforcing `organization_id` + `KnowledgeBaseGrant` in SQL, and expose `POST /api/knowledge-bases/{id}/test-search`.
- [x] **Phase 7 — Controlled URL ingestion:** Implement SSRF-safe public URL crawler using `internal/safehttp/safehttp.go` (redirect/DNS validation, robots.txt, same-domain cap, depth/page/size limits) + manual re-crawl.
- [x] **Phase 8 — Frontend (Knowledge & Data Sources):** Add `Knowledge & Data Sources` navigation with `Knowledge Bases` and `AI Contexts` subsections in `frontend/src/components/layout/navigation.ts`, routes in `frontend/src/router/index.ts`, API client, and Oat UI views (`KnowledgeBasesView.vue`, `KnowledgeBaseDetailView.vue`, search playground, access grants).
- [x] **Phase 9 — Chatbot & Flow integration:** Integrate optional Knowledge Base retrieval into `generateAIResponse()` (`internal/handlers/chatbot_processor.go`) and `execChatAIResponse()` (`internal/handlers/chatbot_graph_runner.go`) while preserving `buildAIContext()` and `AIContext` regression guarantees.
- [x] **Phase 10 — Verification & Regression:** Run full Go backend suite against `pgvector/pgvector:pg17` + Redis, frontend `vitest` / `vue-tsc` / `vite build`, and regression tests for `AIContext` and campaign workers.
