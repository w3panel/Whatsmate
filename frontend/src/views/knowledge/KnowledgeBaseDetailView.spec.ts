// @vitest-environment happy-dom
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en.json'
import { useAuthStore } from '@/stores/auth'
import KnowledgeBaseDetailView from './KnowledgeBaseDetailView.vue'

const pushMock = vi.fn()
const getBaseMock = vi.fn()
const listSourcesMock = vi.fn()
const testSearchMock = vi.fn()
const updateAccessMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: 'kb-1' } }),
  useRouter: () => ({ push: pushMock }),
  RouterLink: { template: '<a><slot /></a>' },
}))

vi.mock('@/services/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/api')>()
  return {
    ...actual,
    accountsService: {
      ...actual.accountsService,
      list: vi.fn().mockResolvedValue({ data: { data: { accounts: [{ name: 'Primary Line' }] } } }),
    },
  }
})

vi.mock('@/services/knowledge', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/knowledge')>()
  return {
    ...actual,
    knowledgeService: {
      ...actual.knowledgeService,
      getBase: (...args: any[]) => getBaseMock(...args),
      listSources: (...args: any[]) => listSourcesMock(...args),
      testSearch: (...args: any[]) => testSearchMock(...args),
      updateAccess: (...args: any[]) => updateAccessMock(...args),
    },
  }
})

const i18n = createI18n({
  legacy: false,
  locale: 'en',
  messages: { en },
})

beforeAll(() => {
  const proto = HTMLDialogElement.prototype as any
  if (!proto.showModal) proto.showModal = function () { this.setAttribute('open', '') }
  if (!proto.close) proto.close = function () { this.removeAttribute('open') }
})

let container: HTMLElement | null = null

beforeEach(() => {
  getBaseMock.mockResolvedValue({
    data: {
      data: {
        knowledge_base: {
          id: 'kb-1',
          organization_id: 'org-1',
          name: 'Support Handbook',
          description: 'Customer service policies',
          status: 'active',
          embedding_provider: 'fts_only',
          embedding_model: '',
          embedding_dim: 0,
          chunk_size: 800,
          chunk_overlap: 120,
          top_k: 5,
          sources_count: 1,
          documents_count: 1,
          chunks_count: 3,
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-04T00:00:00Z',
        },
        grants: [
          {
            module_key: 'chatbot',
            agent_id: '',
            whatsapp_account: '',
            permission: 'query',
            enabled: true,
          },
        ],
      },
    },
  })
  listSourcesMock.mockResolvedValue({
    data: {
      data: {
        sources: [
          {
            id: 'src-1',
            organization_id: 'org-1',
            knowledge_base_id: 'kb-1',
            title: 'Return Policy FAQ',
            source_type: 'faq',
            status: 'indexed',
            active_version: 2,
            chunks_count: 3,
            created_at: '2026-12-04T00:00:00Z',
            updated_at: '2026-12-04T00:00:00Z',
          },
        ],
      },
    },
  })
  testSearchMock.mockResolvedValue({
    data: {
      data: {
        mode: 'fts_only',
        latency_ms: 11,
        selected_source_ids: ['src-1'],
        results: [
          {
            chunk_id: 'chunk-1',
            knowledge_base_id: 'kb-1',
            source_id: 'src-1',
            document_id: 'doc-1',
            source_title: 'Return Policy FAQ',
            source_type: 'faq',
            heading: 'Returns',
            content: 'Unused items are eligible for a full refund within 30 days.',
            token_count: 12,
            vector_score: 0,
            fts_score: 0.72,
            score: 0.0164,
          },
        ],
      },
    },
  })
  updateAccessMock.mockResolvedValue({
    data: {
      data: {
        knowledge_base_id: 'kb-1',
        grants: [{ module_key: 'chatbot', agent_id: '', whatsapp_account: '', permission: 'query', enabled: true }],
      },
    },
  })
  ;(window as any).ot = { toast: vi.fn() }
})

afterEach(() => {
  container?.remove()
  container = null
})

describe('KnowledgeBaseDetailView', () => {
  it('renders sources, runs playground test-search, and saves access grants', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const authStore = useAuthStore()
    authStore.setAuth({
      user: {
        id: 'u-1',
        email: 'admin@example.com',
        full_name: 'Admin User',
        organization_id: 'org-1',
        role: {
          id: 'r-1',
          name: 'admin',
          is_system: true,
          permissions: [
            { id: 'p-1', resource: 'knowledge_bases', action: 'read' },
            { id: 'p-2', resource: 'knowledge_bases', action: 'write' },
            { id: 'p-3', resource: 'knowledge_bases', action: 'delete' },
          ],
        },
      },
    })

    container = document.createElement('div')
    document.body.appendChild(container)

    const app = createApp(KnowledgeBaseDetailView)
    app.config.compilerOptions.isCustomElement = (tag: string) => tag.startsWith('ot-')
    app.use(pinia)
    app.use(i18n)
    app.component('ot-tabs', { template: '<div><slot /></div>' })
    app.component('RouterLink', { template: '<a><slot /></a>' })
    app.mount(container)

    await nextTick()
    await Promise.resolve()
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(container.querySelector('h1')?.textContent).toBe('Support Handbook')
    expect(container.textContent).toContain('Return Policy FAQ')

    // Run test-search playground
    const searchInput = container.querySelector('[data-testid="kb-test-search-input"]') as HTMLInputElement
    expect(searchInput).not.toBeNull()
    searchInput.value = 'refund window'
    searchInput.dispatchEvent(new Event('input'))
    await nextTick()

    const searchBtn = container.querySelector('[data-testid="kb-test-search-btn"]') as HTMLButtonElement
    searchBtn.closest('form')?.dispatchEvent(new Event('submit', { cancelable: true }))
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(testSearchMock).toHaveBeenCalledWith('kb-1', {
      query: 'refund window',
      top_k: 5,
      min_score: undefined,
      source_types: undefined,
    })
    expect(container.textContent).toContain('Unused items are eligible for a full refund within 30 days.')

    // Save access grants
    const saveGrantsBtn = container.querySelector('[data-testid="save-grants-btn"]') as HTMLButtonElement
    saveGrantsBtn.click()
    await nextTick()
    await Promise.resolve()

    expect(updateAccessMock).toHaveBeenCalledTimes(1)
  })
})
