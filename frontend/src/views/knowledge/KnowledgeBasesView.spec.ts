// @vitest-environment happy-dom
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en.json'
import { navigationSections } from '@/components/layout/navigation'
import { useAuthStore } from '@/stores/auth'
import KnowledgeBasesView from './KnowledgeBasesView.vue'

const pushMock = vi.fn()
const listBasesMock = vi.fn()
const createBaseMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: pushMock }),
  RouterLink: { template: '<a><slot /></a>' },
}))

vi.mock('@/services/knowledge', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/knowledge')>()
  return {
    ...actual,
    knowledgeService: {
      ...actual.knowledgeService,
      listBases: (...args: any[]) => listBasesMock(...args),
      createBase: (...args: any[]) => createBaseMock(...args),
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
  pushMock.mockReset()
  listBasesMock.mockReset()
  createBaseMock.mockReset()
  listBasesMock.mockResolvedValue({
    data: {
      data: {
        knowledge_bases: [
          {
            id: 'kb-1',
            organization_id: 'org-1',
            name: 'Support Handbook',
            description: 'Refunds and shipping rules',
            status: 'active',
            embedding_provider: 'openai',
            embedding_model: 'text-embedding-3-small',
            embedding_dim: 1536,
            chunk_size: 800,
            chunk_overlap: 120,
            top_k: 5,
            sources_count: 3,
            documents_count: 4,
            chunks_count: 22,
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-04T00:00:00Z',
          },
        ],
        total: 1,
        page: 1,
        limit: 20,
        total_pages: 1,
      },
    },
  })
  createBaseMock.mockResolvedValue({
    data: {
      data: {
        knowledge_base: { id: 'kb-2', name: 'Sales Playbook' },
      },
    },
  })
  ;(window as any).ot = { toast: vi.fn() }
})

afterEach(() => {
  container?.remove()
  container = null
})

describe('KnowledgeBasesView', () => {
  it('registers Knowledge & Data Sources navigation with Knowledge Bases and AI Contexts', () => {
    const kbSection = navigationSections.find(s => s.label === 'nav.sectionKnowledge')
    expect(kbSection).toBeTruthy()
    expect(kbSection?.items.map(i => i.path)).toEqual(['/knowledge-bases', '/chatbot/ai'])
  })

  it('renders Knowledge Bases list and opens create modal for authorized writers', async () => {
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
            { id: 'p-4', resource: 'chatbot.ai', action: 'read' },
          ],
        },
      },
    })

    container = document.createElement('div')
    document.body.appendChild(container)

    const app = createApp(KnowledgeBasesView)
    app.config.compilerOptions.isCustomElement = (tag: string) => tag.startsWith('ot-')
    app.use(pinia)
    app.use(i18n)
    app.component('ot-dropdown', { template: '<div><slot /></div>' })
    app.component('RouterLink', { template: '<a><slot /></a>' })
    app.mount(container)

    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(container.querySelector('h1')?.textContent).toBe('Knowledge Bases')
    expect(container.textContent).toContain('Support Handbook')
    expect(container.textContent).toContain('openai')
    expect(container.querySelector('[data-testid="new-kb-btn"]')).not.toBeNull()
  })

  it('hides create button when user only has read permission', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const authStore = useAuthStore()
    authStore.setAuth({
      user: {
        id: 'u-2',
        email: 'reader@example.com',
        full_name: 'Reader',
        organization_id: 'org-1',
        role: {
          id: 'r-2',
          name: 'viewer',
          is_system: false,
          permissions: [{ id: 'p-1', resource: 'knowledge_bases', action: 'read' }],
        },
      },
    })

    container = document.createElement('div')
    document.body.appendChild(container)

    const app = createApp(KnowledgeBasesView)
    app.config.compilerOptions.isCustomElement = (tag: string) => tag.startsWith('ot-')
    app.use(pinia)
    app.use(i18n)
    app.component('ot-dropdown', { template: '<div><slot /></div>' })
    app.component('RouterLink', { template: '<a><slot /></a>' })
    app.mount(container)

    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(container.textContent).toContain('Support Handbook')
    expect(container.querySelector('[data-testid="new-kb-btn"]')).toBeNull()
  })
})
