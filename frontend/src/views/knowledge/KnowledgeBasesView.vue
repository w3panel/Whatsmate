<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import {
  knowledgeService,
  type KnowledgeBase,
  type KBEmbeddingProvider,
  type KBStatus,
} from '@/services/knowledge'
import {
  PageHeader,
  DataTable,
  DeleteConfirmDialog,
  SearchInput,
  RowMenu,
  ErrorState,
  type Column,
} from '@/components/shared'
import Modal from '@/components/oat/Modal.vue'
import { toast } from '@/lib/toast'
import { getErrorMessage } from '@/lib/api-utils'
import { debounce } from '@/lib/utils'
import { Layers, Plus, Sparkles, Edit3, Trash2, RefreshCw } from '@/lib/icons'

const { t } = useI18n()
const router = useRouter()
const authStore = useAuthStore()

const canWrite = computed(() => authStore.hasPermission('knowledge_bases', 'write'))
const canDelete = computed(() => authStore.hasPermission('knowledge_bases', 'delete'))
const canViewAIContexts = computed(() => authStore.hasPermission('chatbot.ai', 'read'))

const bases = ref<KnowledgeBase[]>([])
const isLoading = ref(true)
const error = ref<string | null>(null)
const searchQuery = ref('')
const statusFilter = ref<string>('')

const currentPage = ref(1)
const totalItems = ref(0)
const pageSize = 20

const formModalOpen = ref(false)
const editingBase = ref<KnowledgeBase | null>(null)
const isSaving = ref(false)
const form = ref<{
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

const deleteDialogOpen = ref(false)
const baseToDelete = ref<KnowledgeBase | null>(null)
const isDeleting = ref(false)

const columns = computed<Column<KnowledgeBase>[]>(() => [
  { key: 'name', label: t('knowledgeBases.name'), sortable: true },
  { key: 'status', label: t('knowledgeBases.status'), sortable: true },
  { key: 'embedding', label: t('knowledgeBases.embedding') },
  { key: 'sources_count', label: t('knowledgeBases.sources'), sortable: true },
  { key: 'chunks_count', label: t('knowledgeBases.chunks'), sortable: true },
  { key: 'updated_at', label: t('knowledgeBases.updated'), sortable: true },
  { key: 'actions', label: t('common.actions'), align: 'right' },
])

const activeCount = computed(() => bases.value.filter(b => b.status === 'active').length)
const totalSources = computed(() => bases.value.reduce((acc, b) => acc + (b.sources_count || 0), 0))
const totalChunks = computed(() => bases.value.reduce((acc, b) => acc + (b.chunks_count || 0), 0))

const embeddingLocked = computed(() => !!editingBase.value && editingBase.value.chunks_count > 0)

function statusTone(status: string): 'success' | 'warning' | 'neutral' {
  if (status === 'active') return 'success'
  if (status === 'paused') return 'warning'
  return 'neutral'
}

function statusLabel(status: string): string {
  if (status === 'active') return t('knowledgeBases.statusActive')
  if (status === 'paused') return t('knowledgeBases.statusPaused')
  if (status === 'archived') return t('knowledgeBases.statusArchived')
  return status
}

function formatDate(iso?: string): string {
  if (!iso) return '—'
  return new Date(iso).toLocaleDateString()
}

async function fetchBases() {
  isLoading.value = true
  error.value = null
  try {
    const res = await knowledgeService.listBases({
      search: searchQuery.value.trim() || undefined,
      status: statusFilter.value || undefined,
      page: currentPage.value,
      limit: pageSize,
    })
    const payload = (res.data as any).data || res.data
    bases.value = payload.knowledge_bases || []
    totalItems.value = payload.total ?? bases.value.length
  } catch (err) {
    console.error('Failed to fetch knowledge bases:', err)
    error.value = getErrorMessage(err, t('knowledgeBases.loadError'))
    bases.value = []
  } finally {
    isLoading.value = false
  }
}

const debouncedSearch = debounce(() => {
  currentPage.value = 1
  fetchBases()
}, 300)

watch(searchQuery, () => {
  debouncedSearch()
})

watch(statusFilter, () => {
  currentPage.value = 1
  fetchBases()
})

function handlePageChange(page: number) {
  currentPage.value = page
  fetchBases()
}

function openCreateModal() {
  editingBase.value = null
  form.value = {
    name: '',
    description: '',
    status: 'active',
    embedding_provider: 'auto',
    embedding_model: '',
    chunk_size: 800,
    chunk_overlap: 120,
    top_k: 5,
  }
  formModalOpen.value = true
}

function openEditModal(kb: KnowledgeBase) {
  editingBase.value = kb
  form.value = {
    name: kb.name,
    description: kb.description || '',
    status: kb.status,
    embedding_provider: kb.embedding_provider,
    embedding_model: kb.embedding_model || '',
    chunk_size: kb.chunk_size,
    chunk_overlap: kb.chunk_overlap,
    top_k: kb.top_k,
  }
  formModalOpen.value = true
}

async function submitForm() {
  const name = form.value.name.trim()
  if (!name) {
    toast.error(t('validation.required', { field: t('knowledgeBases.name') }))
    return
  }

  isSaving.value = true
  try {
    if (editingBase.value) {
      const payload: Record<string, any> = {
        name,
        description: form.value.description,
        status: form.value.status,
        chunk_size: Number(form.value.chunk_size) || 800,
        chunk_overlap: Number(form.value.chunk_overlap) || 0,
        top_k: Number(form.value.top_k) || 5,
      }
      if (!embeddingLocked.value) {
        payload.embedding_provider = form.value.embedding_provider
        payload.embedding_model = form.value.embedding_model.trim()
      }
      await knowledgeService.updateBase(editingBase.value.id, payload)
      toast.success(t('common.updatedSuccess', { resource: name }))
      formModalOpen.value = false
      await fetchBases()
    } else {
      const res = await knowledgeService.createBase({
        name,
        description: form.value.description,
        status: form.value.status,
        embedding_provider: form.value.embedding_provider,
        embedding_model: form.value.embedding_model.trim() || undefined,
        chunk_size: Number(form.value.chunk_size) || 800,
        chunk_overlap: Number(form.value.chunk_overlap) || 0,
        top_k: Number(form.value.top_k) || 5,
      })
      const created = (res.data as any).data?.knowledge_base
      toast.success(t('common.createdSuccess', { resource: name }))
      formModalOpen.value = false
      if (created?.id) {
        router.push(`/knowledge-bases/${created.id}`)
      } else {
        await fetchBases()
      }
    }
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: name })))
  } finally {
    isSaving.value = false
  }
}

function openDeleteDialog(kb: KnowledgeBase) {
  baseToDelete.value = kb
  deleteDialogOpen.value = true
}

async function confirmDelete() {
  const target = baseToDelete.value
  if (!target) return
  isDeleting.value = true
  try {
    await knowledgeService.deleteBase(target.id)
    toast.success(t('common.deletedSuccess', { resource: target.name }))
    deleteDialogOpen.value = false
    baseToDelete.value = null
    await fetchBases()
  } catch (err) {
    toast.error(getErrorMessage(err, t('common.failedDelete', { resource: target.name })))
  } finally {
    isDeleting.value = false
  }
}

onMounted(() => {
  fetchBases()
})
</script>

<template>
  <div class="flex flex-col h-full">
    <PageHeader
      :title="$t('knowledgeBases.title')"
      :description="$t('knowledgeBases.subtitle')"
      :icon="Layers"
    >
      <template #actions>
        <div class="hstack gap-2">
          <RouterLink v-if="canViewAIContexts" to="/chatbot/ai" class="button outline small">
            <Sparkles :size="14" />
            {{ $t('knowledgeBases.aiContextsLink') }}
          </RouterLink>
          <button type="button" class="outline small" @click="fetchBases">
            <RefreshCw :size="14" />
            {{ $t('common.refresh') }}
          </button>
          <button v-if="canWrite" type="button" class="small" data-testid="new-kb-btn" @click="openCreateModal">
            <Plus :size="16" />
            {{ $t('knowledgeBases.newBase') }}
          </button>
        </div>
      </template>
    </PageHeader>

    <div class="flex-1 scroll-y p-4">
      <div class="container vstack gap-4">
        <div class="stat-grid">
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.title') }}</h4></header>
            <p data-widget-value>{{ totalItems }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.statusActive') }}</h4></header>
            <p data-widget-value>{{ activeCount }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.sources') }}</h4></header>
            <p data-widget-value>{{ totalSources }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('knowledgeBases.chunks') }}</h4></header>
            <p data-widget-value>{{ totalChunks }}</p>
          </article>
        </div>

        <article class="card vstack gap-4">
          <div data-toolbar>
            <div>
              <select v-model="statusFilter" class="w-auto" :aria-label="$t('knowledgeBases.status')">
                <option value="">{{ $t('knowledgeBases.allStatuses') }}</option>
                <option value="active">{{ $t('knowledgeBases.statusActive') }}</option>
                <option value="paused">{{ $t('knowledgeBases.statusPaused') }}</option>
                <option value="archived">{{ $t('knowledgeBases.statusArchived') }}</option>
              </select>
            </div>
            <SearchInput v-model="searchQuery" :placeholder="$t('knowledgeBases.searchPlaceholder')" />
          </div>

          <ErrorState
            v-if="error"
            :title="$t('common.loadErrorTitle')"
            :description="error"
            :retry-label="$t('common.retry')"
            @retry="fetchBases"
          />

          <DataTable
            v-else
            :items="bases"
            :columns="columns"
            :is-loading="isLoading"
            :empty-icon="Layers"
            :empty-title="searchQuery || statusFilter ? $t('knowledgeBases.noMatchingBases') : $t('knowledgeBases.noBasesYet')"
            :empty-description="searchQuery || statusFilter ? $t('knowledgeBases.noMatchingBasesDesc') : $t('knowledgeBases.noBasesYetDesc')"
            server-pagination
            :current-page="currentPage"
            :total-items="totalItems"
            :page-size="pageSize"
            item-name="knowledge bases"
            @page-change="handlePageChange"
          >
            <template #cell-name="{ item: kb }">
              <div class="vstack gap-1">
                <RouterLink :to="`/knowledge-bases/${kb.id}`"><strong>{{ kb.name }}</strong></RouterLink>
                <small v-if="kb.description" class="text-light">{{ kb.description }}</small>
              </div>
            </template>

            <template #cell-status="{ item: kb }">
              <span class="badge" :data-variant="statusTone(kb.status)">
                {{ statusLabel(kb.status) }}
              </span>
            </template>

            <template #cell-embedding="{ item: kb }">
              <div class="hstack gap-1 flex-wrap">
                <span class="badge" data-label>{{ kb.embedding_provider }}</span>
                <small v-if="kb.embedding_model" class="text-light">{{ kb.embedding_model }}</small>
              </div>
            </template>

            <template #cell-sources_count="{ item: kb }">
              <span>{{ kb.sources_count }}</span>
            </template>

            <template #cell-chunks_count="{ item: kb }">
              <span>{{ kb.chunks_count }}</span>
            </template>

            <template #cell-updated_at="{ item: kb }">
              <small class="text-light">{{ formatDate(kb.updated_at) }}</small>
            </template>

            <template #cell-actions="{ item: kb }">
              <div class="hstack items-center justify-end gap-1 flex-nowrap">
                <RouterLink :to="`/knowledge-bases/${kb.id}`" class="button outline small">
                  {{ $t('knowledgeBases.openDetail') }}
                </RouterLink>
                <RowMenu v-if="canWrite || canDelete">
                  <button v-if="canWrite" type="button" role="menuitem" class="ghost" @click="openEditModal(kb)">
                    <Edit3 :size="14" />
                    {{ $t('common.edit') }}
                  </button>
                  <button
                    v-if="canDelete"
                    type="button"
                    role="menuitem"
                    class="ghost"
                    data-variant="danger"
                    @click="openDeleteDialog(kb)"
                  >
                    <Trash2 :size="14" />
                    {{ $t('common.delete') }}
                  </button>
                </RowMenu>
              </div>
            </template>

            <template #empty-action>
              <button v-if="canWrite && !searchQuery && !statusFilter" type="button" class="outline small" @click="openCreateModal">
                <Plus :size="16" />
                {{ $t('knowledgeBases.newBase') }}
              </button>
            </template>
          </DataTable>
        </article>
      </div>
    </div>

    <Modal
      v-model:open="formModalOpen"
      :title="editingBase ? $t('knowledgeBases.editBase') : $t('knowledgeBases.newBase')"
      size="large"
    >
      <form class="vstack gap-2" @submit.prevent="submitForm">
        <div class="row">
          <div class="col-8">
            <label data-field>
              {{ $t('knowledgeBases.name') }} *
              <input v-model="form.name" required placeholder="e.g. Support Policies & Manuals" />
            </label>
          </div>
          <div class="col-4">
            <label data-field>
              {{ $t('knowledgeBases.status') }}
              <select v-model="form.status">
                <option value="active">{{ $t('knowledgeBases.statusActive') }}</option>
                <option value="paused">{{ $t('knowledgeBases.statusPaused') }}</option>
                <option value="archived">{{ $t('knowledgeBases.statusArchived') }}</option>
              </select>
            </label>
          </div>
        </div>

        <label data-field>
          {{ $t('knowledgeBases.description') }}
          <input v-model="form.description" placeholder="Optional scope or intended consumers..." />
        </label>

        <div class="row">
          <div class="col-6">
            <label data-field>
              {{ $t('knowledgeBases.embeddingProvider') }}
              <select v-model="form.embedding_provider" :disabled="embeddingLocked">
                <option value="auto">auto (Org AI provider / FTS fallback)</option>
                <option value="openai">openai (1536d)</option>
                <option value="google">google (768d)</option>
                <option value="fts_only">fts_only (Keyword only)</option>
              </select>
            </label>
          </div>
          <div class="col-6">
            <label data-field>
              {{ $t('knowledgeBases.embeddingModel') }}
              <input
                v-model="form.embedding_model"
                :disabled="embeddingLocked || form.embedding_provider === 'fts_only'"
                placeholder="Optional override (e.g. text-embedding-3-small)"
              />
            </label>
          </div>
        </div>

        <small v-if="embeddingLocked" data-hint>{{ $t('knowledgeBases.settings.embeddingLocked') }}</small>

        <div class="row">
          <div class="col-4">
            <label data-field>
              {{ $t('knowledgeBases.chunkSize') }}
              <input v-model.number="form.chunk_size" type="number" min="200" max="4000" />
            </label>
          </div>
          <div class="col-4">
            <label data-field>
              {{ $t('knowledgeBases.chunkOverlap') }}
              <input v-model.number="form.chunk_overlap" type="number" min="0" max="800" />
            </label>
          </div>
          <div class="col-4">
            <label data-field>
              {{ $t('knowledgeBases.topK') }}
              <input v-model.number="form.top_k" type="number" min="1" max="20" />
            </label>
          </div>
        </div>
      </form>

      <template #footer>
        <button type="button" class="outline" :disabled="isSaving" @click="formModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isSaving"
          :aria-busy="isSaving ? 'true' : undefined"
          data-spinner="small"
          @click="submitForm"
        >
          {{ editingBase ? $t('common.save') : $t('common.create') }}
        </button>
      </template>
    </Modal>

    <DeleteConfirmDialog
      v-model:open="deleteDialogOpen"
      :title="$t('knowledgeBases.deleteBase')"
      :item-name="baseToDelete?.name"
      :is-submitting="isDeleting"
      @confirm="confirmDelete"
    />
  </div>
</template>
