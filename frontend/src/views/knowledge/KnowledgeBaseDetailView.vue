<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { accountsService } from '@/services/api'
import {
  knowledgeService,
  type KnowledgeBase,
  type KnowledgeSource,
  type KnowledgeBaseGrantInput,
  type KnowledgeSearchCandidate,
  type KBEmbeddingProvider,
  type KBStatus,
  type FAQItem,
} from '@/services/knowledge'
import {
  PageHeader,
  DeleteConfirmDialog,
  SearchInput,
  ErrorState,
} from '@/components/shared'
import Modal from '@/components/oat/Modal.vue'
import { toast } from '@/lib/toast'
import { getErrorMessage } from '@/lib/api-utils'
import { debounce } from '@/lib/utils'
import {
  Layers,
  Upload,
  FileText,
  Globe,
  RefreshCw,
  Search,
  ShieldCheck,
  Settings,
  Trash2,
  Plus,
  Save,
  RotateCcw,
} from '@/lib/icons'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const kbId = computed(() => String(route.params.id || ''))
const canWrite = computed(() => authStore.hasPermission('knowledge_bases', 'write'))
const canDelete = computed(() => authStore.hasPermission('knowledge_bases', 'delete'))

const isLoading = ref(true)
const isNotFound = ref(false)
const loadError = ref<string | null>(null)
const kb = ref<KnowledgeBase | null>(null)

// Sources state
const sources = ref<KnowledgeSource[]>([])
const sourcesLoading = ref(false)
const sourceSearch = ref('')
const sourceTypeFilter = ref('')
const sourceStatusFilter = ref('')
const busySourceId = ref<string | null>(null)

// Upload file modal
const uploadModalOpen = ref(false)
const selectedFile = ref<File | null>(null)
const uploadTitle = ref('')
const isUploading = ref(false)

// Manual text / FAQ modal
const textModalOpen = ref(false)
const textForm = ref<{
  title: string
  source_type: 'text' | 'faq'
  content: string
  faqs: FAQItem[]
}>({
  title: '',
  source_type: 'text',
  content: '',
  faqs: [{ question: '', answer: '' }],
})
const isSubmittingText = ref(false)

// URL crawl modal
const urlModalOpen = ref(false)
const urlForm = ref({
  url: '',
  title: '',
  max_pages: 10,
  max_depth: 1,
  respect_robots: true,
})
const isSubmittingURL = ref(false)

// Source delete confirm
const sourceDeleteOpen = ref(false)
const sourceToDelete = ref<KnowledgeSource | null>(null)
const isDeletingSource = ref(false)

// KB delete confirm
const kbDeleteOpen = ref(false)
const isDeletingKB = ref(false)

// Search playground state
const searchQuery = ref('')
const searchTopK = ref(5)
const searchMinScore = ref<number>(0)
const searchSourceTypes = ref<string[]>([])
const isSearching = ref(false)
const searchExecuted = ref(false)
const searchResults = ref<KnowledgeSearchCandidate[]>([])
const searchMeta = ref<{ mode: string; latency_ms: number; embedding_provider?: string; embedding_model?: string } | null>(
  null,
)

// Access grants state
const grants = ref<KnowledgeBaseGrantInput[]>([])
const whatsappAccounts = ref<Array<{ name: string; phone_number?: string }>>([])
const isSavingGrants = ref(false)

// Settings form state
const settingsForm = ref<{
  name: string
  description: string
  status: KBStatus
  embedding_provider: KBEmbeddingProvider
  embedding_model: string
  chunk_size: number
  chunk_overlap: number
  top_k: number
}>({
  name: '',
  description: '',
  status: 'active',
  embedding_provider: 'auto',
  embedding_model: '',
  chunk_size: 800,
  chunk_overlap: 120,
  top_k: 5,
})
const isSavingSettings = ref(false)

const embeddingLocked = computed(() => (kb.value?.chunks_count || 0) > 0)

let pollTimer: ReturnType<typeof setInterval> | null = null

function updatePolling() {
  const hasPending = sources.value.some(s => s.status === 'pending' || s.status === 'processing')
  if (hasPending && !pollTimer) {
    pollTimer = setInterval(() => {
      void fetchSources(true)
      void fetchBaseSummaryOnly()
    }, 3000)
  } else if (!hasPending && pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

onUnmounted(() => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
})

function syncSettingsFromKB(data: KnowledgeBase) {
  settingsForm.value = {
    name: data.name,
    description: data.description || '',
    status: data.status,
    embedding_provider: data.embedding_provider,
    embedding_model: data.embedding_model || '',
    chunk_size: data.chunk_size,
    chunk_overlap: data.chunk_overlap,
    top_k: data.top_k,
  }
  searchTopK.value = data.top_k || 5
}

async function fetchBaseSummaryOnly() {
  if (!kbId.value) return
  try {
    const res = await knowledgeService.getBase(kbId.value)
    const payload = (res.data as any).data || res.data
    if (payload?.knowledge_base) {
      kb.value = payload.knowledge_base
    }
  } catch {
    // Non-fatal background refresh
  }
}

async function loadAll() {
  if (!kbId.value) return
  isLoading.value = true
  isNotFound.value = false
  loadError.value = null
  try {
    const [baseRes, sourcesRes, accRes] = await Promise.all([
      knowledgeService.getBase(kbId.value),
      knowledgeService.listSources(kbId.value, { limit: 100 }),
      accountsService.list().catch(() => null),
    ])
    const basePayload = (baseRes.data as any).data || baseRes.data
    if (!basePayload?.knowledge_base) {
      isNotFound.value = true
      return
    }
    kb.value = basePayload.knowledge_base
    syncSettingsFromKB(basePayload.knowledge_base)

    grants.value = (basePayload.grants || []).map((g: any) => ({
      module_key: g.module_key || 'chatbot',
      agent_id: g.agent_id || '',
      whatsapp_account: g.whatsapp_account || '',
      permission: g.permission || 'query',
      enabled: g.enabled ?? true,
    }))

    const srcPayload = (sourcesRes.data as any).data || sourcesRes.data
    sources.value = srcPayload?.sources || []

    if (accRes) {
      const accData = (accRes.data as any).data || accRes.data
      whatsappAccounts.value = accData?.accounts || accData || []
    }
    updatePolling()
  } catch (err: any) {
    if (err?.response?.status === 404) {
      isNotFound.value = true
    } else {
      loadError.value = getErrorMessage(err, t('knowledgeBases.detailLoadError'))
    }
  } finally {
    isLoading.value = false
  }
}

async function fetchSources(silent = false) {
  if (!kbId.value) return
  if (!silent) sourcesLoading.value = true
  try {
    const res = await knowledgeService.listSources(kbId.value, {
      search: sourceSearch.value.trim() || undefined,
      status: sourceStatusFilter.value || undefined,
      source_type: sourceTypeFilter.value || undefined,
      limit: 100,
    })
    const payload = (res.data as any).data || res.data
    sources.value = payload?.sources || []
    updatePolling()
  } catch (err) {
    if (!silent) {
      toast.error(getErrorMessage(err, t('common.loadErrorTitle')))
    }
  } finally {
    if (!silent) sourcesLoading.value = false
  }
}

const debouncedSourceSearch = debounce(() => {
  void fetchSources()
}, 300)

watch(sourceSearch, () => debouncedSourceSearch())
watch([sourceTypeFilter, sourceStatusFilter], () => {
  void fetchSources()
})

function kbStatusTone(status?: string): 'success' | 'warning' | 'neutral' {
  if (status === 'active') return 'success'
  if (status === 'paused') return 'warning'
  return 'neutral'
}

function sourceStatusTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'indexed') return 'success'
  if (status === 'pending' || status === 'processing') return 'warning'
  if (status === 'failed') return 'danger'
  return 'neutral'
}

function formatDateTime(iso?: string): string {
  if (!iso) return '—'
  return new Date(iso).toLocaleString()
}

// File upload
function onFileChange(e: Event) {
  const target = e.target as HTMLInputElement
  selectedFile.value = target.files?.[0] || null
}

async function submitFileUpload() {
  if (!selectedFile.value) {
    toast.error(t('knowledgeBases.sourcesSection.selectFile'))
    return
  }
  isUploading.value = true
  try {
    await knowledgeService.uploadFileSource(kbId.value, selectedFile.value, uploadTitle.value)
    toast.success(t('common.uploadedSuccess', { resource: selectedFile.value.name }))
    uploadModalOpen.value = false
    selectedFile.value = null
    uploadTitle.value = ''
    await Promise.all([fetchSources(), fetchBaseSummaryOnly()])
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: 'source' })))
  } finally {
    isUploading.value = false
  }
}

// Manual text / FAQ
function addFAQPair() {
  textForm.value.faqs.push({ question: '', answer: '' })
}

function removeFAQPair(index: number) {
  if (textForm.value.faqs.length > 1) {
    textForm.value.faqs.splice(index, 1)
  }
}

async function submitTextSource() {
  if (!textForm.value.title.trim()) {
    toast.error(t('validation.required', { field: t('knowledgeBases.name') }))
    return
  }
  isSubmittingText.value = true
  try {
    const payload =
      textForm.value.source_type === 'faq'
        ? {
            title: textForm.value.title.trim(),
            source_type: 'faq' as const,
            faqs: textForm.value.faqs.filter(f => f.question.trim() && f.answer.trim()),
          }
        : {
            title: textForm.value.title.trim(),
            source_type: 'text' as const,
            content: textForm.value.content,
          }
    await knowledgeService.createTextSource(kbId.value, payload)
    toast.success(t('common.createdSuccess', { resource: textForm.value.title.trim() }))
    textModalOpen.value = false
    textForm.value = { title: '', source_type: 'text', content: '', faqs: [{ question: '', answer: '' }] }
    await Promise.all([fetchSources(), fetchBaseSummaryOnly()])
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: 'source' })))
  } finally {
    isSubmittingText.value = false
  }
}

// URL crawl
async function submitURLSource() {
  if (!urlForm.value.url.trim()) {
    toast.error(t('validation.required', { field: 'URL' }))
    return
  }
  isSubmittingURL.value = true
  try {
    await knowledgeService.createURLSource(kbId.value, {
      url: urlForm.value.url.trim(),
      title: urlForm.value.title.trim() || undefined,
      max_pages: Number(urlForm.value.max_pages) || 10,
      max_depth: Number(urlForm.value.max_depth),
      respect_robots: urlForm.value.respect_robots,
    })
    toast.success(t('common.createdSuccess', { resource: urlForm.value.url.trim() }))
    urlModalOpen.value = false
    urlForm.value = { url: '', title: '', max_pages: 10, max_depth: 1, respect_robots: true }
    await Promise.all([fetchSources(), fetchBaseSummaryOnly()])
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: 'URL source' })))
  } finally {
    isSubmittingURL.value = false
  }
}

// Source lifecycle actions
async function triggerSourceAction(source: KnowledgeSource, action: 'retry' | 'reindex' | 'recrawl') {
  busySourceId.value = source.id
  try {
    if (action === 'retry') await knowledgeService.retrySource(source.id)
    else if (action === 'reindex') await knowledgeService.reindexSource(source.id)
    else await knowledgeService.recrawlSource(source.id)
    toast.success(`${source.title}: ${action} queued`)
    await fetchSources()
  } catch (err) {
    toast.error(getErrorMessage(err, `Failed to ${action} source`))
  } finally {
    busySourceId.value = null
  }
}

function promptDeleteSource(source: KnowledgeSource) {
  sourceToDelete.value = source
  sourceDeleteOpen.value = true
}

async function confirmDeleteSource() {
  const target = sourceToDelete.value
  if (!target) return
  isDeletingSource.value = true
  try {
    await knowledgeService.deleteSource(target.id)
    toast.success(t('common.deletedSuccess', { resource: target.title }))
    sourceDeleteOpen.value = false
    sourceToDelete.value = null
    await Promise.all([fetchSources(), fetchBaseSummaryOnly()])
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedDelete', { resource: target.title })))
  } finally {
    isDeletingSource.value = false
  }
}

// Hybrid search playground
async function runPlaygroundSearch() {
  const q = searchQuery.value.trim()
  if (!q) {
    toast.error(t('knowledgeBases.playground.queryPlaceholder'))
    return
  }
  isSearching.value = true
  try {
    const res = await knowledgeService.testSearch(kbId.value, {
      query: q,
      top_k: Number(searchTopK.value) || 5,
      min_score: Number(searchMinScore.value) || undefined,
      source_types: searchSourceTypes.value.length > 0 ? searchSourceTypes.value : undefined,
    })
    const payload = (res.data as any).data || res.data
    searchResults.value = payload?.results || []
    searchMeta.value = {
      mode: payload?.mode || 'fts_only',
      latency_ms: payload?.latency_ms ?? 0,
      embedding_provider: payload?.embedding_provider,
      embedding_model: payload?.embedding_model,
    }
    searchExecuted.value = true
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.loadErrorTitle')))
  } finally {
    isSearching.value = false
  }
}

function toggleSearchSourceType(type: string) {
  const idx = searchSourceTypes.value.indexOf(type)
  if (idx === -1) searchSourceTypes.value.push(type)
  else searchSourceTypes.value.splice(idx, 1)
}

// Access grants
function addGrantRow() {
  grants.value.push({
    module_key: 'chatbot',
    agent_id: '',
    whatsapp_account: '',
    permission: 'query',
    enabled: true,
  })
}

function removeGrantRow(index: number) {
  grants.value.splice(index, 1)
}

async function saveAccessGrants() {
  isSavingGrants.value = true
  try {
    const res = await knowledgeService.updateAccess(kbId.value, grants.value)
    const payload = (res.data as any).data || res.data
    if (Array.isArray(payload?.grants)) {
      grants.value = payload.grants.map((g: any) => ({
        module_key: g.module_key,
        agent_id: g.agent_id || '',
        whatsapp_account: g.whatsapp_account || '',
        permission: g.permission || 'query',
        enabled: g.enabled ?? true,
      }))
    }
    toast.success(t('integrations.toasts.accessSaved'))
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: 'access grants' })))
  } finally {
    isSavingGrants.value = false
  }
}

// Settings save & KB delete
async function saveSettings() {
  if (!settingsForm.value.name.trim()) {
    toast.error(t('validation.required', { field: t('knowledgeBases.name') }))
    return
  }
  isSavingSettings.value = true
  try {
    const payload: Record<string, any> = {
      name: settingsForm.value.name.trim(),
      description: settingsForm.value.description,
      status: settingsForm.value.status,
      chunk_size: Number(settingsForm.value.chunk_size) || 800,
      chunk_overlap: Number(settingsForm.value.chunk_overlap) || 0,
      top_k: Number(settingsForm.value.top_k) || 5,
    }
    if (!embeddingLocked.value) {
      payload.embedding_provider = settingsForm.value.embedding_provider
      payload.embedding_model = settingsForm.value.embedding_model.trim()
    }
    const res = await knowledgeService.updateBase(kbId.value, payload)
    const updated = ((res.data as any).data || res.data)?.knowledge_base
    if (updated) {
      kb.value = updated
      syncSettingsFromKB(updated)
    }
    toast.success(t('common.updatedSuccess', { resource: settingsForm.value.name.trim() }))
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: settingsForm.value.name })))
  } finally {
    isSavingSettings.value = false
  }
}

async function confirmDeleteKB() {
  if (!kb.value) return
  isDeletingKB.value = true
  try {
    await knowledgeService.deleteBase(kb.value.id)
    toast.success(t('common.deletedSuccess', { resource: kb.value.name }))
    router.push('/knowledge-bases')
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedDelete', { resource: kb.value.name })))
  } finally {
    isDeletingKB.value = false
  }
}

onMounted(() => {
  loadAll()
})
</script>

<template>
  <div class="flex flex-col h-full">
    <PageHeader
      :title="kb?.name || $t('knowledgeBases.title')"
      :icon="Layers"
      back-link="/knowledge-bases"
    >
      <template #actions>
        <div v-if="kb" class="hstack gap-2 flex-wrap">
          <span class="badge" :data-variant="kbStatusTone(kb.status)">{{ kb.status }}</span>
          <span class="badge" data-label>
            {{ kb.embedding_provider }}<template v-if="kb.embedding_model"> / {{ kb.embedding_model }}</template>
          </span>
          <button type="button" class="outline small" @click="loadAll">
            <RefreshCw :size="14" />
            {{ $t('knowledgeBases.sourcesSection.refresh') }}
          </button>
        </div>
      </template>
    </PageHeader>

    <div
      v-if="isLoading"
      class="flex-1 flex items-center justify-center"
      role="status"
      aria-busy="true"
      data-spinner="large"
    />

    <ErrorState
      v-else-if="loadError"
      :title="$t('common.loadErrorTitle')"
      :description="loadError"
      :retry-label="$t('common.retry')"
      class="flex-1"
      @retry="loadAll"
    />

    <ErrorState
      v-else-if="isNotFound"
      :title="$t('knowledgeBases.notFound')"
      :description="$t('knowledgeBases.detailLoadError')"
      class="flex-1"
    />

    <div v-else-if="kb" class="flex-1 scroll-y p-4">
      <div class="container vstack gap-4">
        <p v-if="kb.description" class="text-light">{{ kb.description }}</p>

        <div class="stat-grid">
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.sources') }}</h4></header>
            <p data-widget-value>{{ kb.sources_count }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.documents') }}</h4></header>
            <p data-widget-value>{{ kb.documents_count }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.chunks') }}</h4></header>
            <p data-widget-value>{{ kb.chunks_count }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.chunking') }}</h4></header>
            <p data-widget-value>{{ kb.chunk_size }} / {{ kb.chunk_overlap }}</p>
          </article>
        </div>

        <ot-tabs>
          <div role="tablist">
            <button type="button" role="tab">
              <FileText :size="16" />
              {{ $t('knowledgeBases.tabs.sources') }}
            </button>
            <button type="button" role="tab">
              <Search :size="16" />
              {{ $t('knowledgeBases.tabs.search') }}
            </button>
            <button type="button" role="tab">
              <ShieldCheck :size="16" />
              {{ $t('knowledgeBases.tabs.access') }}
            </button>
            <button type="button" role="tab">
              <Settings :size="16" />
              {{ $t('knowledgeBases.tabs.settings') }}
            </button>
          </div>

          <!-- TAB 1: Sources -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header class="hstack justify-between flex-wrap gap-3">
                <div>
                  <h3>{{ $t('knowledgeBases.sourcesSection.title') }}</h3>
                  <small class="text-light">{{ $t('knowledgeBases.sourcesSection.subtitle') }}</small>
                </div>
                <div v-if="canWrite" class="hstack gap-2 flex-wrap">
                  <button type="button" class="outline small" data-testid="upload-file-btn" @click="uploadModalOpen = true">
                    <Upload :size="14" />
                    {{ $t('knowledgeBases.sourcesSection.uploadFile') }}
                  </button>
                  <button type="button" class="outline small" data-testid="add-text-btn" @click="textModalOpen = true">
                    <FileText :size="14" />
                    {{ $t('knowledgeBases.sourcesSection.addTextFaq') }}
                  </button>
                  <button type="button" class="small" data-testid="crawl-url-btn" @click="urlModalOpen = true">
                    <Globe :size="14" />
                    {{ $t('knowledgeBases.sourcesSection.crawlUrl') }}
                  </button>
                </div>
              </header>

              <div data-toolbar>
                <div>
                  <select v-model="sourceTypeFilter" class="w-auto" :aria-label="$t('knowledgeBases.sourcesSection.colType')">
                    <option value="">{{ $t('knowledgeBases.sourcesSection.allTypes') }}</option>
                    <option value="file">File</option>
                    <option value="text">Text</option>
                    <option value="faq">FAQ</option>
                    <option value="url">URL</option>
                  </select>
                  <select v-model="sourceStatusFilter" class="w-auto" :aria-label="$t('knowledgeBases.sourcesSection.colStatus')">
                    <option value="">{{ $t('knowledgeBases.allStatuses') }}</option>
                    <option value="pending">Pending</option>
                    <option value="processing">Processing</option>
                    <option value="indexed">Indexed</option>
                    <option value="failed">Failed</option>
                  </select>
                </div>
                <SearchInput v-model="sourceSearch" :placeholder="$t('knowledgeBases.sourcesSection.searchPlaceholder')" />
              </div>

              <div v-if="!sourcesLoading && sources.length === 0" data-empty>
                <FileText :size="24" />
                <strong>{{ $t('knowledgeBases.sourcesSection.noSourcesYet') }}</strong>
                <span>{{ $t('knowledgeBases.sourcesSection.noSourcesYetDesc') }}</span>
              </div>

              <div v-else class="scroll-x">
                <table>
                  <thead>
                    <tr>
                      <th>{{ $t('knowledgeBases.sourcesSection.colTitle') }}</th>
                      <th>{{ $t('knowledgeBases.sourcesSection.colType') }}</th>
                      <th>{{ $t('knowledgeBases.sourcesSection.colStatus') }}</th>
                      <th>{{ $t('knowledgeBases.sourcesSection.colVersion') }}</th>
                      <th>{{ $t('knowledgeBases.sourcesSection.colChunks') }}</th>
                      <th>{{ $t('knowledgeBases.sourcesSection.colLastIndexed') }}</th>
                      <th style="text-align: right">{{ $t('common.actions') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="src in sources" :key="src.id">
                      <td>
                        <div class="vstack gap-1">
                          <strong>{{ src.title }}</strong>
                          <small v-if="src.file_name" class="text-light">{{ src.file_name }}</small>
                          <a
                            v-else-if="src.source_url"
                            :href="src.source_url"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="text-light"
                          >
                            <small>{{ src.source_url }}</small>
                          </a>
                          <small v-if="src.error_message" style="color: var(--danger)">{{ src.error_message }}</small>
                        </div>
                      </td>
                      <td>
                        <span class="badge" data-label>{{ src.source_type }}</span>
                      </td>
                      <td>
                        <span class="badge" :data-variant="sourceStatusTone(src.status)">{{ src.status }}</span>
                      </td>
                      <td>v{{ src.active_version }}</td>
                      <td>{{ src.chunks_count ?? 0 }}</td>
                      <td><small class="text-light">{{ formatDateTime(src.last_indexed_at) }}</small></td>
                      <td style="text-align: right">
                        <div class="hstack justify-end gap-1 flex-nowrap">
                          <button
                            v-if="canWrite && src.status === 'failed'"
                            type="button"
                            class="outline small"
                            :disabled="busySourceId === src.id"
                            @click="triggerSourceAction(src, 'retry')"
                          >
                            <RotateCcw :size="14" />
                            {{ $t('knowledgeBases.sourcesSection.retry') }}
                          </button>
                          <button
                            v-if="canWrite && src.source_type !== 'url'"
                            type="button"
                            class="outline small"
                            :disabled="busySourceId === src.id"
                            @click="triggerSourceAction(src, 'reindex')"
                          >
                            <RefreshCw :size="14" />
                            {{ $t('knowledgeBases.sourcesSection.reindex') }}
                          </button>
                          <button
                            v-if="canWrite && src.source_type === 'url'"
                            type="button"
                            class="outline small"
                            :disabled="busySourceId === src.id"
                            @click="triggerSourceAction(src, 'recrawl')"
                          >
                            <Globe :size="14" />
                            {{ $t('knowledgeBases.sourcesSection.recrawl') }}
                          </button>
                          <button
                            v-if="canDelete"
                            type="button"
                            class="ghost small"
                            data-variant="danger"
                            :aria-label="$t('knowledgeBases.sourcesSection.deleteSource')"
                            @click="promptDeleteSource(src)"
                          >
                            <Trash2 :size="14" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </article>
          </div>

          <!-- TAB 2: Hybrid Search Playground -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header>
                <h3>{{ $t('knowledgeBases.playground.title') }}</h3>
                <small class="text-light">{{ $t('knowledgeBases.playground.subtitle') }}</small>
              </header>

              <form class="vstack gap-3" @submit.prevent="runPlaygroundSearch">
                <label data-field>
                  {{ $t('knowledgeBases.playground.queryLabel') }}
                  <input
                    v-model="searchQuery"
                    data-testid="kb-test-search-input"
                    :placeholder="$t('knowledgeBases.playground.queryPlaceholder')"
                  />
                </label>

                <div class="hstack gap-4 flex-wrap items-end">
                  <label data-field class="w-auto">
                    {{ $t('knowledgeBases.playground.topKLabel') }}
                    <input v-model.number="searchTopK" type="number" min="1" max="20" style="width: 6rem" />
                  </label>
                  <label data-field class="w-auto">
                    {{ $t('knowledgeBases.playground.minScoreLabel') }}
                    <input v-model.number="searchMinScore" type="number" min="0" max="1" step="0.05" style="width: 7rem" />
                  </label>
                  <div class="hstack gap-2 flex-wrap">
                    <label v-for="tp in ['file', 'text', 'faq', 'url']" :key="tp" class="hstack gap-1">
                      <input
                        type="checkbox"
                        :checked="searchSourceTypes.includes(tp)"
                        @change="toggleSearchSourceType(tp)"
                      />
                      <small>{{ tp }}</small>
                    </label>
                  </div>
                  <button
                    type="submit"
                    data-testid="kb-test-search-btn"
                    :disabled="isSearching"
                    :aria-busy="isSearching ? 'true' : undefined"
                    data-spinner="small"
                  >
                    <Search v-if="!isSearching" :size="14" />
                    {{ isSearching ? $t('knowledgeBases.playground.searching') : $t('knowledgeBases.playground.runSearch') }}
                  </button>
                </div>
              </form>

              <div v-if="searchMeta" class="hstack gap-2 flex-wrap">
                <span class="badge" data-label>{{ $t('knowledgeBases.playground.mode') }}: {{ searchMeta.mode }}</span>
                <span class="badge" data-label>{{ $t('knowledgeBases.playground.latency') }}: {{ searchMeta.latency_ms }} ms</span>
                <span class="badge" data-label>{{ $t('knowledgeBases.playground.hits') }}: {{ searchResults.length }}</span>
                <span v-if="searchMeta.embedding_model" class="badge" data-label>
                  {{ searchMeta.embedding_provider }} / {{ searchMeta.embedding_model }}
                </span>
              </div>

              <div v-if="searchExecuted && searchResults.length === 0" data-empty>
                <strong>{{ $t('knowledgeBases.playground.noResults') }}</strong>
                <span>{{ $t('knowledgeBases.playground.noResultsDesc') }}</span>
              </div>

              <div v-else-if="searchResults.length > 0" class="vstack gap-3">
                <article v-for="(hit, idx) in searchResults" :key="hit.chunk_id" class="card vstack gap-2">
                  <header class="hstack justify-between flex-wrap gap-2">
                    <div class="hstack gap-2 flex-wrap">
                      <strong>#{{ idx + 1 }} {{ hit.source_title }}</strong>
                      <span class="badge" data-label>{{ hit.source_type }}</span>
                      <span v-if="hit.heading" class="badge" data-label>{{ hit.heading }}</span>
                    </div>
                    <div class="hstack gap-1 flex-wrap">
                      <span class="badge" data-variant="success">
                        {{ $t('knowledgeBases.playground.rrfScore') }}: {{ hit.score.toFixed(4) }}
                      </span>
                      <span v-if="hit.vector_score > 0" class="badge" data-label>
                        {{ $t('knowledgeBases.playground.vectorScore') }}: {{ hit.vector_score.toFixed(3) }}
                      </span>
                      <span v-if="hit.fts_score > 0" class="badge" data-label>
                        {{ $t('knowledgeBases.playground.ftsScore') }}: {{ hit.fts_score.toFixed(3) }}
                      </span>
                    </div>
                  </header>
                  <p class="pre-wrap">{{ hit.content }}</p>
                  <footer class="hstack justify-between flex-wrap gap-2">
                    <small v-if="hit.source_url" class="text-light">{{ hit.source_url }}</small>
                    <small v-else-if="hit.file_name" class="text-light">{{ hit.file_name }}</small>
                    <small v-else />
                    <small class="text-light">{{ hit.token_count }} tokens</small>
                  </footer>
                </article>
              </div>
            </article>
          </div>

          <!-- TAB 3: Access Grants -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header class="hstack justify-between flex-wrap gap-2">
                <div>
                  <h3>{{ $t('knowledgeBases.access.title') }}</h3>
                  <small class="text-light">{{ $t('knowledgeBases.access.subtitle') }}</small>
                </div>
                <div v-if="canWrite" class="hstack gap-2">
                  <button type="button" class="outline small" data-testid="add-grant-btn" @click="addGrantRow">
                    <Plus :size="14" />
                    {{ $t('knowledgeBases.access.addGrant') }}
                  </button>
                  <button
                    type="button"
                    class="small"
                    data-testid="save-grants-btn"
                    :disabled="isSavingGrants"
                    :aria-busy="isSavingGrants ? 'true' : undefined"
                    data-spinner="small"
                    @click="saveAccessGrants"
                  >
                    <Save v-if="!isSavingGrants" :size="14" />
                    {{ $t('knowledgeBases.access.saveGrants') }}
                  </button>
                </div>
              </header>

              <div v-if="grants.length === 0" data-empty>
                <ShieldCheck :size="24" />
                <strong>{{ $t('knowledgeBases.access.noGrants') }}</strong>
                <span>{{ $t('knowledgeBases.access.noGrantsDesc') }}</span>
              </div>

              <div v-else class="vstack gap-3">
                <article v-for="(grant, idx) in grants" :key="idx" class="card vstack gap-2">
                  <div class="row items-end">
                    <div class="col-3">
                      <label data-field>
                        {{ $t('knowledgeBases.access.module') }}
                        <select v-model="grant.module_key" :disabled="!canWrite">
                          <option value="chatbot">chatbot</option>
                          <option value="sales_agent">sales_agent</option>
                          <option value="support_agent">support_agent</option>
                        </select>
                      </label>
                    </div>
                    <div class="col-3">
                      <label data-field>
                        {{ $t('knowledgeBases.access.agentId') }}
                        <input
                          v-model="grant.agent_id"
                          :disabled="!canWrite"
                          placeholder="* (all agents) or ID"
                        />
                      </label>
                    </div>
                    <div class="col-3">
                      <label data-field>
                        {{ $t('knowledgeBases.access.whatsappAccount') }}
                        <input
                          v-model="grant.whatsapp_account"
                          :disabled="!canWrite"
                          list="kb-wa-accounts"
                          placeholder="* (all accounts) or account"
                        />
                      </label>
                    </div>
                    <div class="col-2">
                      <label data-field>
                        {{ $t('knowledgeBases.access.permission') }}
                        <select v-model="grant.permission" :disabled="!canWrite">
                          <option value="query">query</option>
                          <option value="read">read</option>
                        </select>
                      </label>
                    </div>
                    <div class="col-1">
                      <div class="hstack justify-between items-center gap-2">
                        <input
                          type="checkbox"
                          role="switch"
                          v-model="grant.enabled"
                          :disabled="!canWrite"
                          :aria-label="$t('knowledgeBases.access.enabled')"
                        />
                        <button
                          v-if="canWrite"
                          type="button"
                          class="ghost small icon"
                          data-variant="danger"
                          :aria-label="$t('common.delete')"
                          @click="removeGrantRow(idx)"
                        >
                          <Trash2 :size="14" />
                        </button>
                      </div>
                    </div>
                  </div>
                </article>
                <datalist id="kb-wa-accounts">
                  <option v-for="acc in whatsappAccounts" :key="acc.name" :value="acc.name" />
                </datalist>
              </div>
            </article>
          </div>

          <!-- TAB 4: Configuration -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header class="hstack justify-between flex-wrap gap-2">
                <h3>{{ $t('knowledgeBases.settings.title') }}</h3>
                <button
                  v-if="canWrite"
                  type="button"
                  class="small"
                  :disabled="isSavingSettings"
                  :aria-busy="isSavingSettings ? 'true' : undefined"
                  data-spinner="small"
                  @click="saveSettings"
                >
                  <Save v-if="!isSavingSettings" :size="14" />
                  {{ $t('knowledgeBases.settings.saveSettings') }}
                </button>
              </header>

              <div class="vstack gap-3">
                <label data-field>
                  {{ $t('knowledgeBases.name') }} *
                  <input v-model="settingsForm.name" :disabled="!canWrite" />
                </label>

                <label data-field>
                  {{ $t('knowledgeBases.description') }}
                  <textarea v-model="settingsForm.description" rows="2" :disabled="!canWrite" />
                </label>

                <div class="row">
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.status') }}
                      <select v-model="settingsForm.status" :disabled="!canWrite">
                        <option value="active">{{ $t('knowledgeBases.statusActive') }}</option>
                        <option value="paused">{{ $t('knowledgeBases.statusPaused') }}</option>
                        <option value="archived">{{ $t('knowledgeBases.statusArchived') }}</option>
                      </select>
                    </label>
                  </div>
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.embeddingProvider') }}
                      <select v-model="settingsForm.embedding_provider" :disabled="!canWrite || embeddingLocked">
                        <option value="auto">auto</option>
                        <option value="openai">openai</option>
                        <option value="google">google</option>
                        <option value="fts_only">fts_only</option>
                      </select>
                    </label>
                  </div>
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.embeddingModel') }}
                      <input v-model="settingsForm.embedding_model" :disabled="!canWrite || embeddingLocked" />
                    </label>
                  </div>
                </div>

                <small v-if="embeddingLocked" data-hint>{{ $t('knowledgeBases.settings.embeddingLocked') }}</small>

                <div class="row">
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.chunkSize') }}
                      <input v-model.number="settingsForm.chunk_size" type="number" min="200" max="4000" :disabled="!canWrite" />
                    </label>
                  </div>
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.chunkOverlap') }}
                      <input v-model.number="settingsForm.chunk_overlap" type="number" min="0" max="800" :disabled="!canWrite" />
                    </label>
                  </div>
                  <div class="col-4">
                    <label data-field>
                      {{ $t('knowledgeBases.topK') }}
                      <input v-model.number="settingsForm.top_k" type="number" min="1" max="20" :disabled="!canWrite" />
                    </label>
                  </div>
                </div>
              </div>

              <div v-if="canDelete" class="hstack justify-end">
                <button type="button" class="outline small" data-variant="danger" @click="kbDeleteOpen = true">
                  <Trash2 :size="14" />
                  {{ $t('knowledgeBases.deleteBase') }}
                </button>
              </div>
            </article>
          </div>
        </ot-tabs>
      </div>
    </div>

    <!-- Upload File Modal -->
    <Modal v-model:open="uploadModalOpen" :title="$t('knowledgeBases.sourcesSection.uploadModalTitle')">
      <form class="vstack gap-3" @submit.prevent="submitFileUpload">
        <small class="text-light">{{ $t('knowledgeBases.sourcesSection.uploadHint') }}</small>
        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.selectFile') }} *
          <input type="file" accept=".pdf,.docx,.txt,.md,.csv" @change="onFileChange" />
        </label>
        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.optionalTitle') }}
          <input v-model="uploadTitle" placeholder="Defaults to filename" />
        </label>
      </form>
      <template #footer>
        <button type="button" class="outline" :disabled="isUploading" @click="uploadModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isUploading || !selectedFile"
          :aria-busy="isUploading ? 'true' : undefined"
          data-spinner="small"
          @click="submitFileUpload"
        >
          {{ $t('knowledgeBases.sourcesSection.uploadFile') }}
        </button>
      </template>
    </Modal>

    <!-- Manual Text / FAQ Modal -->
    <Modal v-model:open="textModalOpen" :title="$t('knowledgeBases.sourcesSection.textModalTitle')" size="large">
      <form class="vstack gap-3" @submit.prevent="submitTextSource">
        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.sourceTitle') }} *
          <input v-model="textForm.title" required placeholder="e.g. Refund & Shipping Policy" />
        </label>

        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.sourceType') }}
          <select v-model="textForm.source_type">
            <option value="text">{{ $t('knowledgeBases.sourcesSection.typeText') }}</option>
            <option value="faq">{{ $t('knowledgeBases.sourcesSection.typeFaq') }}</option>
          </select>
        </label>

        <label v-if="textForm.source_type === 'text'" data-field>
          {{ $t('knowledgeBases.sourcesSection.textContent') }} *
          <textarea v-model="textForm.content" rows="6" placeholder="Paste markdown or plain text knowledge..." />
        </label>

        <div v-else class="vstack gap-3">
          <div v-for="(pair, idx) in textForm.faqs" :key="idx" class="card vstack gap-2">
            <div class="hstack justify-between">
              <small><strong>Q&A #{{ idx + 1 }}</strong></small>
              <button
                v-if="textForm.faqs.length > 1"
                type="button"
                class="ghost small"
                data-variant="danger"
                @click="removeFAQPair(idx)"
              >
                <Trash2 :size="14" />
              </button>
            </div>
            <label data-field>
              {{ $t('knowledgeBases.sourcesSection.faqQuestion') }}
              <input v-model="pair.question" placeholder="What is the return window?" />
            </label>
            <label data-field>
              {{ $t('knowledgeBases.sourcesSection.faqAnswer') }}
              <textarea v-model="pair.answer" rows="2" placeholder="Customers can return unused items within 30 days..." />
            </label>
          </div>
          <button type="button" class="outline small" @click="addFAQPair">
            <Plus :size="14" />
            {{ $t('knowledgeBases.sourcesSection.faqAddPair') }}
          </button>
        </div>
      </form>
      <template #footer>
        <button type="button" class="outline" :disabled="isSubmittingText" @click="textModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isSubmittingText"
          :aria-busy="isSubmittingText ? 'true' : undefined"
          data-spinner="small"
          @click="submitTextSource"
        >
          {{ $t('common.save') }}
        </button>
      </template>
    </Modal>

    <!-- Crawl URL Modal -->
    <Modal v-model:open="urlModalOpen" :title="$t('knowledgeBases.sourcesSection.urlModalTitle')">
      <form class="vstack gap-3" @submit.prevent="submitURLSource">
        <small class="text-light">{{ $t('knowledgeBases.sourcesSection.urlSafetyNote') }}</small>
        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.urlLabel') }} *
          <input v-model="urlForm.url" type="url" required placeholder="https://docs.example.com/" />
        </label>
        <label data-field>
          {{ $t('knowledgeBases.sourcesSection.optionalTitle') }}
          <input v-model="urlForm.title" placeholder="Optional display name" />
        </label>
        <div class="grid gap-3" style="grid-template-columns: repeat(2, minmax(0, 1fr))">
          <label data-field>
            {{ $t('knowledgeBases.sourcesSection.maxPages') }}
            <input v-model.number="urlForm.max_pages" type="number" min="1" max="25" />
          </label>
          <label data-field>
            {{ $t('knowledgeBases.sourcesSection.maxDepth') }}
            <input v-model.number="urlForm.max_depth" type="number" min="0" max="3" />
          </label>
        </div>
        <label class="hstack gap-2">
          <input v-model="urlForm.respect_robots" type="checkbox" />
          <span>{{ $t('knowledgeBases.sourcesSection.respectRobots') }}</span>
        </label>
      </form>
      <template #footer>
        <button type="button" class="outline" :disabled="isSubmittingURL" @click="urlModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isSubmittingURL"
          :aria-busy="isSubmittingURL ? 'true' : undefined"
          data-spinner="small"
          @click="submitURLSource"
        >
          {{ $t('knowledgeBases.sourcesSection.crawlUrl') }}
        </button>
      </template>
    </Modal>

    <DeleteConfirmDialog
      v-model:open="sourceDeleteOpen"
      :title="$t('knowledgeBases.sourcesSection.deleteSource')"
      :item-name="sourceToDelete?.title"
      :is-submitting="isDeletingSource"
      @confirm="confirmDeleteSource"
    />

    <DeleteConfirmDialog
      v-model:open="kbDeleteOpen"
      :title="$t('knowledgeBases.deleteBase')"
      :item-name="kb?.name"
      :is-submitting="isDeletingKB"
      @confirm="confirmDeleteKB"
    />
  </div>
</template>
