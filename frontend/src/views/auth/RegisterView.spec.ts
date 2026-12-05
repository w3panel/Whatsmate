// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en.json'
import RegisterView from './RegisterView.vue'

const pushMock = vi.fn()
const registerMock = vi.fn()
let currentQuery: Record<string, string> = {}

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>()
  return {
    ...actual,
    useRouter: () => ({ push: pushMock }),
    useRoute: () => ({ query: currentQuery }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    register: registerMock,
  }),
}))

const i18n = createI18n({
  legacy: false,
  locale: 'en',
  messages: { en },
})

const otToast = vi.fn()
let container: HTMLElement | null = null

beforeEach(() => {
  currentQuery = {}
  pushMock.mockReset()
  registerMock.mockReset()
  registerMock.mockResolvedValue(undefined)
  otToast.mockReset()
  ;(window as any).ot = { toast: otToast }
})

afterEach(() => {
  container?.remove()
  container = null
})

async function mountRegisterView() {
  const pinia = createPinia()
  setActivePinia(pinia)
  container = document.createElement('div')
  document.body.appendChild(container)

  const app = createApp(RegisterView)
  app.use(pinia)
  app.use(i18n)
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(container)
  await nextTick()
  return container
}

describe('RegisterView', () => {
  it('renders workspace name field without ?org= and submits organization_name', async () => {
    const root = await mountRegisterView()
    const orgInput = root.querySelector('input#organizationName') as HTMLInputElement
    const nameInput = root.querySelector('input#fullName') as HTMLInputElement
    const emailInput = root.querySelector('input#email') as HTMLInputElement
    const passInput = root.querySelector('input#password') as HTMLInputElement
    const confirmInput = root.querySelector('input#confirmPassword') as HTMLInputElement

    expect(orgInput).toBeTruthy()
    orgInput.value = 'Acme Store'
    orgInput.dispatchEvent(new Event('input'))
    nameInput.value = 'Jane Doe'
    nameInput.dispatchEvent(new Event('input'))
    emailInput.value = 'jane@example.com'
    emailInput.dispatchEvent(new Event('input'))
    passInput.value = 'securepassword123'
    passInput.dispatchEvent(new Event('input'))
    confirmInput.value = 'securepassword123'
    confirmInput.dispatchEvent(new Event('input'))

    root.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await nextTick()
    await Promise.resolve()

    expect(registerMock).toHaveBeenCalledWith({
      full_name: 'Jane Doe',
      email: 'jane@example.com',
      password: 'securepassword123',
      organization_name: 'Acme Store',
    })
    expect(pushMock).toHaveBeenCalledWith('/')
  })

  it('hides workspace name field when ?org= invite param is present', async () => {
    currentQuery = { org: 'org-uuid-1' }
    const root = await mountRegisterView()

    expect(root.querySelector('input#organizationName')).toBeNull()
    const nameInput = root.querySelector('input#fullName') as HTMLInputElement
    const emailInput = root.querySelector('input#email') as HTMLInputElement
    const passInput = root.querySelector('input#password') as HTMLInputElement
    const confirmInput = root.querySelector('input#confirmPassword') as HTMLInputElement

    nameInput.value = 'Invited Agent'
    nameInput.dispatchEvent(new Event('input'))
    emailInput.value = 'agent@example.com'
    emailInput.dispatchEvent(new Event('input'))
    passInput.value = 'securepassword123'
    passInput.dispatchEvent(new Event('input'))
    confirmInput.value = 'securepassword123'
    confirmInput.dispatchEvent(new Event('input'))

    root.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await nextTick()
    await Promise.resolve()

    expect(registerMock).toHaveBeenCalledWith({
      full_name: 'Invited Agent',
      email: 'agent@example.com',
      password: 'securepassword123',
      organization_id: 'org-uuid-1',
    })
  })
})
