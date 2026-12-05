// @vitest-environment happy-dom
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en.json'
import IntegrationsView from './IntegrationsView.vue'

vi.mock('@/services/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/api')>()
  return {
    ...actual,
    integrationsService: {
      ...actual.integrationsService,
      listConnectors: vi.fn().mockResolvedValue({
        data: {
          data: {
            connectors: [
              {
                key: 'shopify',
                name: 'Shopify',
                category: 'ecommerce',
                description: 'Sync products, inventory quantities, customers, and orders via the Shopify Admin API.',
                auth_type: 'api_token',
                status: 'available',
                default_api_version: '2025-01',
                capabilities: ['products.read', 'inventory.read', 'orders.read'],
                recommended_modules: ['sales_agent', 'chatbot'],
                fields: [
                  { key: 'base_url', label: 'Shopify store domain', type: 'url', required: true, placeholder: 'https://your-store.myshopify.com' },
                  { key: 'access_token', label: 'Admin API access token', type: 'password', required: true, placeholder: 'shpat_...', secret: true },
                ],
              },
            ],
          },
        },
      }),
      listConnections: vi.fn().mockResolvedValue({
        data: {
          data: {
            connections: [
              {
                id: 'conn-shopify-1',
                organization_id: 'org-1',
                connector_key: 'shopify',
                display_name: 'Acme Shopify',
                status: 'active',
                auth_type: 'api_token',
                base_url: 'https://acme.myshopify.com',
                api_version: '2025-01',
                external_account_id: 'acme.myshopify.com',
                has_credentials: true,
                capabilities: ['products.read', 'inventory.read', 'orders.read'],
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
      listSyncJobs: vi.fn().mockResolvedValue({ data: { data: { sync_jobs: [] } } }),
    },
  }
})

const i18n = createI18n({
  legacy: false,
  locale: 'en',
  messages: { en },
})

const otToast = vi.fn()

beforeAll(() => {
  const proto = HTMLDialogElement.prototype as any
  if (!proto.showModal) proto.showModal = function () { this.setAttribute('open', '') }
  if (!proto.close) proto.close = function () { this.removeAttribute('open') }
})

let container: HTMLElement | null = null

beforeEach(() => {
  otToast.mockReset()
  ;(window as any).ot = { toast: otToast }
})

afterEach(() => {
  container?.remove()
  container = null
})

describe('IntegrationsView', () => {
  it('renders connected Shopify system and connector catalogue', async () => {
    container = document.createElement('div')
    document.body.appendChild(container)

    const app = createApp(IntegrationsView)
    app.config.compilerOptions.isCustomElement = (tag: string) => tag.startsWith('ot-')
    app.use(i18n)
    app.component('ot-tabs', { template: '<div><slot /></div>' })
    app.component('RouterLink', { template: '<a><slot /></a>' })
    app.mount(container)

    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(container.querySelector('h1')?.textContent).toBe('Integration Hub')
    expect(container.textContent).toContain('Acme Shopify')
    expect(container.textContent).toContain('https://acme.myshopify.com')
    expect(container.textContent).toContain('Shopify')
  })
})
