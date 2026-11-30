<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Modal from '@/components/oat/Modal.vue'
import { accountsService } from '@/services/api'
import { wsService } from '@/services/websocket'
import { encodeQRCode } from '@/lib/qrcode'
import { getErrorMessage } from '@/lib/api-utils'
import { toast } from '@/lib/toast'
import { QrCode, RefreshCw, CheckCircle2, Loader2, AlertCircle } from '@/lib/icons'

const props = defineProps<{
  open: boolean
  accountId?: string | null
  accountName?: string
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  connected: []
}>()

const { t } = useI18n()

type Step = 'form' | 'scan' | 'connected'

const step = ref<Step>('form')
const isLoadingConfig = ref(false)
const isSubmitting = ref(false)
const isRefreshing = ref(false)
const errorMsg = ref('')

const gatewayConfig = ref<{
  enabled: boolean
  default_provider: string
  has_default_gateway: boolean
}>({
  enabled: false,
  default_provider: 'waha',
  has_default_gateway: false,
})

const form = ref({
  name: '',
  provider: 'waha',
  gateway_url: '',
  gateway_api_key: '',
  is_default_incoming: false,
  is_default_outgoing: false,
  auto_read_receipt: false,
})

const activeAccountId = ref<string | null>(null)
const qrCode = ref('')
const qrImage = ref('')
const sessionStatus = ref('scan_qr')
const connectedPhone = ref('')
const connectedName = ref('')

let pollTimer: number | null = null
let unsubscribeWS: (() => void) | null = null

const qrSvg = computed(() => {
  if (!qrCode.value) return null
  try {
    return encodeQRCode(qrCode.value)
  } catch {
    return null
  }
})

const modalTitle = computed(() => {
  if (step.value === 'connected') {
    return t('accounts.qrConnectedTitle', 'WhatsApp Connected')
  }
  if (step.value === 'scan') {
    return t('accounts.qrScanTitle', 'Scan QR Code with WhatsApp')
  }
  return t('accounts.qrConnectTitle', 'Connect WhatsApp via QR Code')
})

watch(
  () => props.open,
  async open => {
    if (open) {
      await initDialog()
    } else {
      cleanupListeners()
    }
  },
)

onUnmounted(() => {
  cleanupListeners()
})

function cleanupListeners() {
  if (pollTimer !== null) {
    window.clearInterval(pollTimer)
    pollTimer = null
  }
  if (unsubscribeWS) {
    unsubscribeWS()
    unsubscribeWS = null
  }
}

async function initDialog() {
  errorMsg.value = ''
  qrCode.value = ''
  qrImage.value = ''
  connectedPhone.value = ''
  connectedName.value = ''

  if (props.accountId) {
    activeAccountId.value = props.accountId
    step.value = 'scan'
    startListeners()
    await fetchOrReconnectExisting(props.accountId)
    return
  }

  activeAccountId.value = null
  step.value = 'form'
  isLoadingConfig.value = true
  try {
    const res = await accountsService.getQRConfig()
    const data = res.data?.data || res.data
    if (data) {
      gatewayConfig.value = {
        enabled: !!data.enabled,
        default_provider: data.default_provider || 'waha',
        has_default_gateway: !!data.has_default_gateway,
      }
      form.value.provider = gatewayConfig.value.default_provider
    }
  } catch {
    // Non-fatal; user can still enter a custom gateway URL.
  } finally {
    isLoadingConfig.value = false
  }
}

async function fetchOrReconnectExisting(id: string) {
  isRefreshing.value = true
  errorMsg.value = ''
  try {
    const res = await accountsService.getQR(id)
    applySessionResponse(res.data?.data || res.data)
    if (sessionStatus.value === 'disconnected' || (!qrCode.value && !qrImage.value && step.value === 'scan')) {
      const rec = await accountsService.reconnectQR(id)
      applySessionResponse(rec.data?.data || rec.data)
    }
  } catch (e) {
    errorMsg.value = getErrorMessage(e, t('accounts.qrFetchFailed', 'Failed to load QR code'))
  } finally {
    isRefreshing.value = false
  }
}

async function submitCreate() {
  if (!form.value.name.trim()) {
    toast.error(t('accounts.qrNameRequired', 'Account name is required'))
    return
  }
  if (!gatewayConfig.value.has_default_gateway && !form.value.gateway_url.trim()) {
    toast.error(t('accounts.qrGatewayRequired', 'Gateway URL is required'))
    return
  }

  isSubmitting.value = true
  errorMsg.value = ''
  try {
    const res = await accountsService.createQR({
      name: form.value.name.trim(),
      provider: form.value.provider,
      gateway_url: form.value.gateway_url.trim() || undefined,
      gateway_api_key: form.value.gateway_api_key.trim() || undefined,
      is_default_incoming: form.value.is_default_incoming,
      is_default_outgoing: form.value.is_default_outgoing,
      auto_read_receipt: form.value.auto_read_receipt,
    })
    const payload = res.data?.data || res.data
    activeAccountId.value = payload.account?.id || null
    step.value = 'scan'
    applySessionResponse(payload)
    startListeners()
  } catch (e) {
    errorMsg.value = getErrorMessage(e, t('accounts.qrStartFailed', 'Failed to start QR connection'))
    toast.error(errorMsg.value)
  } finally {
    isSubmitting.value = false
  }
}

async function refreshQR() {
  if (!activeAccountId.value) return
  isRefreshing.value = true
  errorMsg.value = ''
  try {
    const res = await accountsService.reconnectQR(activeAccountId.value)
    applySessionResponse(res.data?.data || res.data)
  } catch (e) {
    errorMsg.value = getErrorMessage(e, t('accounts.qrRefreshFailed', 'Failed to refresh QR code'))
  } finally {
    isRefreshing.value = false
  }
}

function startListeners() {
  cleanupListeners()
  unsubscribeWS = wsService.onQREvent((type, payload) => {
    if (!activeAccountId.value || payload?.account_id !== activeAccountId.value) return
    if (type === 'qr_update') {
      if (payload.qr_code) qrCode.value = payload.qr_code
      if (payload.qr_image) qrImage.value = payload.qr_image
      if (payload.status) sessionStatus.value = payload.status
    } else if (type === 'qr_status') {
      if (payload.status === 'active' || payload.gateway_status === 'connected') {
        markConnected(payload.phone_number, payload.display_name)
      } else if (payload.gateway_status) {
        sessionStatus.value = payload.gateway_status
      }
    }
  })

  pollTimer = window.setInterval(async () => {
    if (!activeAccountId.value || step.value !== 'scan') return
    try {
      const res = await accountsService.getQR(activeAccountId.value)
      applySessionResponse(res.data?.data || res.data)
    } catch {
      // Ignore transient polling errors; user can manually refresh.
    }
  }, 3000)
}

function applySessionResponse(data: any) {
  const session = data?.session
  const account = data?.account
  if (session) {
    sessionStatus.value = session.status || sessionStatus.value
    if (session.qr_code) qrCode.value = session.qr_code
    if (session.qr_image) qrImage.value = session.qr_image
    if (session.status === 'connected') {
      markConnected(session.phone_number || account?.phone_number, session.display_name || account?.display_name)
      return
    }
  }
  if (account?.status === 'active') {
    markConnected(account.phone_number, account.display_name)
  }
}

function markConnected(phone?: string, displayName?: string) {
  connectedPhone.value = phone || ''
  connectedName.value = displayName || ''
  step.value = 'connected'
  cleanupListeners()
  toast.success(t('accounts.qrConnectedToast', 'WhatsApp connected via QR code!'))
  emit('connected')
}

function close() {
  cleanupListeners()
  emit('update:open', false)
}
</script>

<template>
  <Modal :open="open" :title="modalTitle" @update:open="val => !val && close()">
    <!-- Step 1: New QR account configuration -->
    <form v-if="step === 'form'" class="vstack gap-3" @submit.prevent="submitCreate">
      <div v-if="errorMsg" role="alert" data-variant="danger">
        <AlertCircle :size="16" />
        <span>{{ errorMsg }}</span>
      </div>

      <label data-field>
        {{ $t('accounts.accountName', 'Account Name') }} *
        <input
          v-model="form.name"
          :placeholder="$t('accounts.accountNamePlaceholder', 'e.g., main business line')"
          required
        />
      </label>

      <label data-field>
        {{ $t('accounts.qrProvider', 'Gateway Provider') }}
        <select v-model="form.provider">
          <option value="waha">WAHA (WhatsApp HTTP API)</option>
          <option value="evolution">Evolution API v2</option>
          <option value="generic">Generic Baileys Bridge</option>
        </select>
      </label>

      <label data-field>
        <span>
          {{ $t('accounts.qrGatewayUrl', 'Gateway URL') }}
          <span v-if="!gatewayConfig.has_default_gateway">*</span>
          <small v-else class="text-light">({{ $t('accounts.optionalOverride', 'optional override') }})</small>
        </span>
        <input
          v-model="form.gateway_url"
          type="url"
          :placeholder="gatewayConfig.has_default_gateway ? $t('accounts.qrUsingDefaultGateway', 'Using server default gateway') : 'http://localhost:3000'"
          :required="!gatewayConfig.has_default_gateway"
        />
      </label>

      <label data-field>
        <span>
          {{ $t('accounts.qrGatewayApiKey', 'Gateway API Key') }}
          <small class="text-light">({{ $t('common.optional', 'Optional') }})</small>
        </span>
        <input v-model="form.gateway_api_key" type="password" autocomplete="off" />
      </label>

      <label data-field>
        <span class="hstack justify-between">
          <span>{{ $t('accounts.defaultIncoming', 'Default for incoming messages') }}</span>
          <input v-model="form.is_default_incoming" type="checkbox" role="switch" />
        </span>
      </label>
      <label data-field>
        <span class="hstack justify-between">
          <span>{{ $t('accounts.defaultOutgoing', 'Default for outgoing messages') }}</span>
          <input v-model="form.is_default_outgoing" type="checkbox" role="switch" />
        </span>
      </label>
      <label data-field>
        <span class="hstack justify-between">
          <span>{{ $t('accounts.autoReadReceipt', 'Automatically send read receipts') }}</span>
          <input v-model="form.auto_read_receipt" type="checkbox" role="switch" />
        </span>
      </label>

      <div class="hstack justify-end gap-2">
        <button type="button" class="outline" @click="close">{{ $t('common.cancel') }}</button>
        <button type="submit" :aria-busy="isSubmitting" :disabled="isSubmitting || isLoadingConfig">
          <QrCode v-if="!isSubmitting" :size="16" />
          {{ isSubmitting ? $t('accounts.qrStarting', 'Starting...') : $t('accounts.qrGenerate', 'Generate QR Code') }}
        </button>
      </div>
    </form>

    <!-- Step 2: Scan QR Code -->
    <div v-else-if="step === 'scan'" class="vstack gap-4 items-center">
      <div v-if="errorMsg" role="alert" data-variant="danger">
        <AlertCircle :size="16" />
        <span>{{ errorMsg }}</span>
      </div>

      <div class="card p-4 vstack items-center gap-3">
        <img
          v-if="qrImage"
          :src="qrImage"
          alt="WhatsApp QR Code"
          class="media-preview"
        />
        <svg
          v-else-if="qrSvg"
          :viewBox="qrSvg.viewBox"
          width="224"
          height="224"
          role="img"
          aria-label="WhatsApp QR Code"
        >
          <rect width="100%" height="100%" fill="#ffffff" />
          <path :d="qrSvg.path" fill="#000000" />
        </svg>
        <div v-else class="vstack items-center gap-2 p-4">
          <Loader2 :size="32" />
          <small class="text-light">{{ $t('accounts.qrWaiting', 'Waiting for QR code from gateway...') }}</small>
        </div>
      </div>

      <ol class="text-light">
        <li>{{ $t('accounts.qrStep1', 'Open WhatsApp on your phone') }}</li>
        <li>{{ $t('accounts.qrStep2', 'Tap Menu or Settings and select Linked Devices') }}</li>
        <li>{{ $t('accounts.qrStep3', 'Tap Link a Device and point your phone at this QR code') }}</li>
      </ol>

      <div class="hstack justify-between w-100 gap-2">
        <button type="button" class="outline small" :aria-busy="isRefreshing" :disabled="isRefreshing" @click="refreshQR">
          <RefreshCw v-if="!isRefreshing" :size="14" />
          {{ $t('accounts.qrRefresh', 'Refresh QR') }}
        </button>
        <button type="button" class="outline small" @click="close">{{ $t('common.close') }}</button>
      </div>
    </div>

    <!-- Step 3: Connected -->
    <div v-else class="vstack gap-4 items-center">
      <CheckCircle2 :size="40" />
      <div class="vstack gap-1">
        <strong>{{ $t('accounts.qrConnectedHeading', 'Device linked successfully') }}</strong>
        <p v-if="connectedName || connectedPhone" class="text-light">
          <span v-if="connectedName">{{ connectedName }}</span>
          <span v-if="connectedName && connectedPhone"> · </span>
          <code v-if="connectedPhone">{{ connectedPhone }}</code>
        </p>
      </div>
      <button type="button" @click="close">{{ $t('common.done') }}</button>
    </div>
  </Modal>
</template>
