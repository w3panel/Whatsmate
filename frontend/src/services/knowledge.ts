import { api } from './api'

export type KBStatus = 'active' | 'paused' | 'archived'
export type KBEmbeddingProvider = 'auto' | 'openai' | 'google' | 'fts_only'
export type KBSourceType = 'file' | 'text' | 'faq' | 'url'
export type KBSourceStatus = 'pending' | 'processing' | 'indexed' | 'failed'
export type KBModuleKey = 'chatbot' | 'sales_agent' | 'support_agent'
export type KBGrantPermission = 'read' | 'query'

export interface KnowledgeBase {
  id: string
  organization_id: string
  name: string
  description: string
  status: KBStatus
  embedding_provider: KBEmbeddingProvider
  embedding_model: string
  embedding_dim: number
  chunk_size: number
  chunk_overlap: number
  top_k: number
  sources_count: number
  documents_count: number
  chunks_count: number
  created_by_name?: string
  updated_by_name?: string
  created_at: string
  updated_at: string
}

export interface KnowledgeBaseGrant {
  id?: string
  knowledge_base_id?: string
  module_key: KBModuleKey
  agent_id: string
  whatsapp_account: string
  permission: KBGrantPermission
  enabled: boolean
  created_at?: string
}

export interface KnowledgeBaseGrantInput {
  module_key: KBModuleKey
  agent_id?: string
  whatsapp_account?: string
  permission?: KBGrantPermission
  enabled?: boolean
}

export interface KnowledgeSource {
  id: string
  organization_id: string
  knowledge_base_id: string
  title: string
  source_type: KBSourceType
  status: KBSourceStatus
  error_message?: string
  file_name?: string
  mime_type?: string
  file_size?: number
  source_url?: string
  raw_content?: string
  content_hash?: string
  crawl_config?: {
    max_pages?: number
    max_depth?: number
    respect_robots?: boolean
  }
  metadata?: Record<string, any>
  active_version: number
  chunks_count?: number
  last_indexed_at?: string
  created_at: string
  updated_at: string
}

export interface KnowledgeIngestionJob {
  id: string
  knowledge_base_id: string
  source_id: string
  document_id?: string
  job_type: 'ingest' | 'reindex' | 'recrawl'
  status: 'queued' | 'running' | 'completed' | 'failed'
  target_version: number
  attempts: number
  max_attempts: number
  error_message?: string
  started_at?: string
  completed_at?: string
  created_at: string
}

export interface FAQItem {
  question: string
  answer: string
}

export interface KnowledgeSearchCandidate {
  chunk_id: string
  knowledge_base_id: string
  source_id: string
  document_id: string
  source_title: string
  source_type: KBSourceType
  source_url?: string
  file_name?: string
  heading?: string
  content: string
  token_count: number
  last_indexed_at?: string
  metadata?: Record<string, any>
  vector_score: number
  fts_score: number
  score: number
}

export interface KnowledgeTestSearchResponse {
  results: KnowledgeSearchCandidate[]
  mode: string
  latency_ms: number
  embedding_provider?: string
  embedding_model?: string
  selected_source_ids: string[]
}

export interface CreateKnowledgeBasePayload {
  name: string
  description?: string
  status?: KBStatus
  embedding_provider?: KBEmbeddingProvider
  embedding_model?: string
  chunk_size?: number
  chunk_overlap?: number
  top_k?: number
}

export interface UpdateKnowledgeBasePayload {
  name?: string
  description?: string
  status?: KBStatus
  embedding_provider?: KBEmbeddingProvider
  embedding_model?: string
  chunk_size?: number
  chunk_overlap?: number
  top_k?: number
}

export const knowledgeService = {
  listBases: (params?: { search?: string; status?: string; page?: number; limit?: number }) =>
    api.get<{
      data: {
        knowledge_bases: KnowledgeBase[]
        total: number
        page: number
        limit: number
        total_pages: number
      }
    }>('/knowledge-bases', { params }),

  createBase: (data: CreateKnowledgeBasePayload) =>
    api.post<{ data: { knowledge_base: KnowledgeBase; message: string } }>('/knowledge-bases', data),

  getBase: (id: string) =>
    api.get<{ data: { knowledge_base: KnowledgeBase; grants: KnowledgeBaseGrant[] } }>(`/knowledge-bases/${id}`),

  updateBase: (id: string, data: UpdateKnowledgeBasePayload) =>
    api.put<{ data: { knowledge_base: KnowledgeBase; message: string } }>(`/knowledge-bases/${id}`, data),

  deleteBase: (id: string) =>
    api.delete<{ data: { message: string } }>(`/knowledge-bases/${id}`),

  getAccess: (id: string) =>
    api.get<{ data: { knowledge_base_id: string; grants: KnowledgeBaseGrant[] } }>(`/knowledge-bases/${id}/access`),

  updateAccess: (id: string, grants: KnowledgeBaseGrantInput[]) =>
    api.put<{ data: { knowledge_base_id: string; grants: KnowledgeBaseGrant[]; message: string } }>(
      `/knowledge-bases/${id}/access`,
      { grants },
    ),

  listSources: (
    kbId: string,
    params?: { search?: string; status?: string; source_type?: string; page?: number; limit?: number },
  ) =>
    api.get<{
      data: {
        sources: KnowledgeSource[]
        total: number
        page: number
        limit: number
        total_pages: number
      }
    }>(`/knowledge-bases/${kbId}/sources`, { params }),

  getSource: (sourceId: string) =>
    api.get<{ data: { source: KnowledgeSource; latest_job?: KnowledgeIngestionJob } }>(
      `/knowledge-sources/${sourceId}`,
    ),

  deleteSource: (sourceId: string) =>
    api.delete<{ data: { message: string } }>(`/knowledge-sources/${sourceId}`),

  uploadFileSource: (kbId: string, file: File, title?: string) => {
    const formData = new FormData()
    formData.append('file', file)
    if (title?.trim()) {
      formData.append('title', title.trim())
    }
    return api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-bases/${kbId}/sources/files`,
      formData,
    )
  },

  createTextSource: (
    kbId: string,
    data: { title: string; source_type: 'text' | 'faq'; content?: string; faqs?: FAQItem[] },
  ) =>
    api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-bases/${kbId}/sources/text`,
      data,
    ),

  createURLSource: (
    kbId: string,
    data: { url: string; title?: string; max_pages?: number; max_depth?: number; respect_robots?: boolean },
  ) =>
    api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-bases/${kbId}/sources/urls`,
      data,
    ),

  retrySource: (sourceId: string) =>
    api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-sources/${sourceId}/retry`,
    ),

  reindexSource: (sourceId: string) =>
    api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-sources/${sourceId}/reindex`,
    ),

  recrawlSource: (sourceId: string) =>
    api.post<{ data: { source: KnowledgeSource; job: KnowledgeIngestionJob; message: string } }>(
      `/knowledge-sources/${sourceId}/recrawl`,
    ),

  testSearch: (
    kbId: string,
    data: { query: string; top_k?: number; min_score?: number; source_types?: string[] },
  ) =>
    api.post<{ data: KnowledgeTestSearchResponse }>(`/knowledge-bases/${kbId}/test-search`, data),
}
