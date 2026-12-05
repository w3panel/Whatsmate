// @vitest-environment happy-dom
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en.json'
import SalesAgentView from './SalesAgentView.vue'

vi.mock('@/services/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/api')>()
  return {
    ...actual,
    accountsService: {
      ...actual.accountsService,
      list: vi.fn().mockResolvedValue({
        data: {
          data: {
            accounts: [
              { id: 'acc-1', name: 'Primary Store Line', phone_number: '+1 555 0101', status: 'active' },
            ],
          },
        },
      }),
    },
    chatbotService: {
      ...actual.chatbotService,
      getSettings: vi.fn().mockResolvedValue({
        data: {
          data: {
            settings: {
              ai_enabled: true,
              ai_provider: 'openai',
              ai_model: 'gpt-4o-mini',
            },
          },
        },
      }),
    },
    integrationsService: {
      ...actual.integrationsService,
      listConnections: vi.fn().mockResolvedValue({
        data: {
          data: {
            connections: [
              {
                id: 'conn-1',
                organization_id: 'org-1',
                connector_key: 'shopify',
                display_name: 'Shopify Store',
                status: 'active',
                auth_type: 'api_token',
                base_url: 'https://acme.myshopify.com',
                api_version: '2025-01',
                external_account_id: 'acme.myshopify.com',
                has_credentials: true,
                capabilities: ['products.read', 'inventory.read'],
                module_access: { sales_agent: ['products.read', 'inventory.read'] },
                field_mappings: {},
                created_at: '',
                updated_at: '',
              },
            ],
          },
        },
      }),
      listNormalizedProducts: vi.fn().mockResolvedValue({ data: { data: { products: [] } } }),
      listNormalizedOrders: vi.fn().mockResolvedValue({ data: { data: { orders: [] } } }),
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

const otToast = vi.fn()

beforeEach(() => {
  localStorage.clear()
  otToast.mockReset()
  ;(window as any).ot = { toast: otToast }
})

afterEach(() => {
  container?.remove()
  container = null
})

async function mountSalesAgentView() {
  const pinia = createPinia()
  setActivePinia(pinia)
  container = document.createElement('div')
  document.body.appendChild(container)

  const app = createApp(SalesAgentView)
  app.config.compilerOptions.isCustomElement = (tag: string) => tag.startsWith('ot-')
  app.use(pinia)
  app.use(i18n)
  app.component('ot-tabs', { template: '<div><slot /></div>' })
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(container)

  await nextTick()
  await Promise.resolve()
  await nextTick()

  return { container, app }
}

describe('SalesAgentView', () => {
  it('renders the separated Sales Agent page with Smart Sales Assistant and live channel option', async () => {
    const { container: root } = await mountSalesAgentView()

    expect(root.querySelector('h1')?.textContent).toBe('AI Sales Agent')
    expect(root.textContent).toContain('Smart Sales Assistant')
    expect(root.textContent).toContain('Primary Store Line (+1 555 0101)')
    expect(root.textContent).toContain('openai · gpt-4o-mini')
  })

  it('approves a pending order draft and records the approval in logs', async () => {
    const { container: root } = await mountSalesAgentView()

    const approveBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.trim() === 'Approve',
    ) as HTMLButtonElement | undefined

    expect(approveBtn).toBeDefined()
    approveBtn!.click()
    await nextTick()

    expect(root.textContent).toContain('approved')
    expect(root.textContent).toContain('APR-2041')
    expect(otToast).toHaveBeenCalled()
  })

  it('runs a test prompt in the playground and queues a new approval draft', async () => {
    const { container: root } = await mountSalesAgentView()

    const orderPromptBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('Order 2x Smart Watch Sport'),
    ) as HTMLButtonElement | undefined

    expect(orderPromptBtn).toBeDefined()
    orderPromptBtn!.click()
    await nextTick()

    expect(root.textContent).toContain('Priya Sharma (Test)')
    expect(root.textContent).toContain('2x Smart Watch Sport')
  })

  it('resets agent status, approvals, playground chat, and filters when Reset sample data is confirmed', async () => {
    const { container: root } = await mountSalesAgentView()

    // Mutate agent status
    const pauseBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('Pause agent'),
    ) as HTMLButtonElement | undefined
    expect(pauseBtn).toBeDefined()
    pauseBtn!.click()
    await nextTick()
    expect(root.textContent).toContain('Activate agent')

    // Trigger playground prompt (handover) while paused or after reactivating
    const activateBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('Activate agent'),
    ) as HTMLButtonElement | undefined
    activateBtn!.click()
    await nextTick()

    const handoverPromptBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('I want to speak with a human agent'),
    ) as HTMLButtonElement | undefined
    expect(handoverPromptBtn).toBeDefined()
    handoverPromptBtn!.click()
    await nextTick()
    expect(root.textContent).toContain('I am transferring you to a human sales specialist now')
    expect(root.textContent).toContain('Resume AI')

    // Re-pause and approve order APR-2041
    const pauseAgainBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('Pause agent'),
    ) as HTMLButtonElement | undefined
    pauseAgainBtn!.click()
    await nextTick()

    const approveBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.trim() === 'Approve',
    ) as HTMLButtonElement | undefined
    expect(approveBtn).toBeDefined()
    approveBtn!.click()
    await nextTick()
    expect(root.textContent).toContain('approved')

    // Click "Reset sample data" in the header (no confirmation dialog)
    const resetDemoBtn = Array.from(root.querySelectorAll('button')).find(
      b => b.textContent?.includes('Reset sample data'),
    ) as HTMLButtonElement | undefined
    expect(resetDemoBtn).toBeDefined()
    resetDemoBtn!.click()
    await nextTick()

    expect(root.querySelector('dialog[open]')).toBeNull()
    expect(root.textContent).toContain('Pause agent')
    expect(root.textContent).not.toContain('I am transferring you to a human sales specialist now')
    expect(root.textContent).not.toContain('Resume AI')
    expect(root.textContent).not.toContain('Admin · Just now')
    expect(root.textContent).toContain('No order drafts pending')
    expect(root.textContent).toContain('No leads captured yet')
    expect(root.textContent).toContain('No tool executions recorded')
    expect(root.textContent).not.toContain('APR-2041')
    expect(root.textContent).not.toContain('LEAD-901')
    expect(root.textContent).not.toContain('LOG-501')
    expect(otToast).toHaveBeenCalled()
  })
})
