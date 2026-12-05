<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  PageHeader,
  DataTable,
  SearchInput,
  type Column,
} from '@/components/shared'
import Modal from '@/components/oat/Modal.vue'
import SalesAgentPlayground from './SalesAgentPlayground.vue'
import {
  INITIAL_TOOL_CATALOG,
  DEFAULT_TOOL_POLICIES,
  createInitialAgents,
  createInitialApprovals,
  createInitialLeads,
  createInitialLogs,
  type SampleProduct,
  type SampleOrder,
  type SalesAgentProfile,
  type SalesOrderApproval,
  type SalesLeadRecord,
  type SalesToolExecutionLog,
  type BusinessCategory,
  type ToolPolicy,
  type SalesToolKey,
} from './salesAgentData'
import { accountsService, chatbotService, integrationsService, type IntegrationConnection } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/lib/toast'
import {
  Store,
  Plus,
  Power,
  Settings,
  Sparkles,
  ShieldCheck,
  Users,
  TrendingUp,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  Layers,
  Clock,
  RotateCcw,
  Info,
  Network,
} from '@/lib/icons'

const { t } = useI18n()
const authStore = useAuthStore()

const STORAGE_KEY = 'whatomate.sales_agent_studio.v1'

interface LiveChannelOption {
  id: string
  name: string
  phone?: string
  status: string
  isLive: boolean
}

interface InheritedAIConfig {
  loaded: boolean
  ai_enabled: boolean
  ai_provider: string
  ai_model: string
}

const agents = ref<SalesAgentProfile[]>(createInitialAgents())
const selectedAgentId = ref<string>(agents.value[0].id)
const approvals = ref<SalesOrderApproval[]>(createInitialApprovals())
const leads = ref<SalesLeadRecord[]>(createInitialLeads())
const logs = ref<SalesToolExecutionLog[]>(createInitialLogs())

const liveChannels = ref<LiveChannelOption[]>([])
const liveConnections = ref<IntegrationConnection[]>([])
const liveProducts = ref<SampleProduct[]>([])
const liveOrders = ref<SampleOrder[]>([])
const inheritedAI = ref<InheritedAIConfig>({
  loaded: false,
  ai_enabled: false,
  ai_provider: '',
  ai_model: '',
})
const customApiKeyDraft = ref('')
const logSearchQuery = ref('')
const leadSearchQuery = ref('')
const playgroundResetKey = ref(0)

// Dialog states
const createDialogOpen = ref(false)
const newAgentForm = ref({
  name: '',
  description: '',
  businessType: 'ecommerce' as BusinessCategory,
  channelId: 'sample-main-business',
})

const aiProviders = [
  { value: 'openai', label: 'OpenAI', models: ['gpt-4o', 'gpt-4o-mini', 'gpt-4-turbo'] },
  { value: 'openrouter', label: 'OpenRouter', models: ['openrouter/free', 'google/gemma-4-26b-a4b-it:free', 'google/gemma-4-31b-it:free'] },
  { value: 'anthropic', label: 'Anthropic', models: ['claude-3-5-sonnet-latest', 'claude-3-5-haiku-latest'] },
  { value: 'google', label: 'Google AI', models: ['gemini-2.0-flash', 'gemini-2.0-flash-lite', 'gemini-1.5-flash'] },
]

const selectedAgent = computed<SalesAgentProfile>(() => {
  return agents.value.find(a => a.id === selectedAgentId.value) ?? agents.value[0]
})

const availableCustomModels = computed(() => {
  const provider = aiProviders.find(p => p.value === selectedAgent.value.customProvider)
  return provider?.models ?? []
})

const channelOptions = computed<LiveChannelOption[]>(() => {
  if (liveChannels.value.length > 0) {
    return liveChannels.value
  }
  return [
    {
      id: 'sample-main-business',
      name: 'Main Business Number',
      phone: '+1 555 0100',
      status: 'sample',
      isLive: false,
    },
  ]
})

const activeAgentsCount = computed(() => agents.value.filter(a => a.status === 'active').length)
const pendingApprovalsCount = computed(() => approvals.value.filter(a => a.status === 'pending').length)
const totalConversations = computed(() =>
  agents.value.reduce((sum, a) => sum + a.conversationsHandled, 0),
)

const statCards = computed(() => [
  { key: 'agents', title: t('salesAgent.stats.activeAgents'), value: activeAgentsCount.value },
  { key: 'conversations', title: t('salesAgent.stats.conversations'), value: totalConversations.value },
  { key: 'leads', title: t('salesAgent.stats.leadsCaptured'), value: leads.value.length },
  { key: 'approvals', title: t('salesAgent.stats.pendingApprovals'), value: pendingApprovalsCount.value },
])

const filteredLeads = computed(() => {
  const q = leadSearchQuery.value.trim().toLowerCase()
  if (!q) return leads.value
  return leads.value.filter(
    l =>
      l.contactName.toLowerCase().includes(q) ||
      l.interest.toLowerCase().includes(q) ||
      l.phone.toLowerCase().includes(q),
  )
})

const filteredLogs = computed(() => {
  const q = logSearchQuery.value.trim().toLowerCase()
  if (!q) return logs.value
  return logs.value.filter(
    entry =>
      entry.toolKey.toLowerCase().includes(q) ||
      entry.summary.toLowerCase().includes(q) ||
      entry.contact.toLowerCase().includes(q) ||
      entry.connector.toLowerCase().includes(q),
  )
})

const leadColumns = computed<Column<SalesLeadRecord>[]>(() => [
  { key: 'contactName', label: t('salesAgent.leads.contact'), sortable: true },
  { key: 'interest', label: t('salesAgent.leads.interest'), sortable: true },
  { key: 'budget', label: t('salesAgent.leads.budget') },
  { key: 'stage', label: t('salesAgent.leads.stage'), sortable: true },
  { key: 'sourceConversation', label: t('salesAgent.leads.source') },
  { key: 'createdAt', label: t('common.createdAt') },
])

const logColumns = computed<Column<SalesToolExecutionLog>[]>(() => [
  { key: 'timestamp', label: t('common.time'), sortable: true },
  { key: 'toolKey', label: t('salesAgent.logs.tool'), sortable: true },
  { key: 'connector', label: t('salesAgent.logs.connector'), sortable: true },
  { key: 'contact', label: t('salesAgent.logs.contact') },
  { key: 'status', label: t('common.status'), sortable: true },
  { key: 'durationMs', label: t('salesAgent.logs.duration') },
  { key: 'summary', label: t('salesAgent.logs.summary') },
])

function loadPersistedState() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed.agents) && parsed.agents.length > 0) {
      agents.value = parsed.agents
      selectedAgentId.value = parsed.selectedAgentId || parsed.agents[0].id
    }
    if (Array.isArray(parsed.approvals)) approvals.value = parsed.approvals
    if (Array.isArray(parsed.leads)) leads.value = parsed.leads
    if (Array.isArray(parsed.logs)) logs.value = parsed.logs
  } catch {
    // Ignore malformed local prototype state
  }
}

function persistState() {
  try {
    localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({
        selectedAgentId: selectedAgentId.value,
        agents: agents.value,
        approvals: approvals.value,
        leads: leads.value,
        logs: logs.value,
      }),
    )
  } catch {
    // Ignore storage quota errors
  }
}

watch([agents, selectedAgentId, approvals, leads, logs], persistState, { deep: true })

async function fetchLiveWorkspaceContext() {
  const [accountsResult, chatbotResult, connectionsResult, productsResult, ordersResult] = await Promise.allSettled([
    accountsService.list(),
    chatbotService.getSettings(),
    integrationsService.listConnections(),
    integrationsService.listNormalizedProducts(),
    integrationsService.listNormalizedOrders(),
  ])

  if (accountsResult.status === 'fulfilled') {
    const raw = accountsResult.value.data?.data?.accounts ?? accountsResult.value.data?.accounts ?? accountsResult.value.data?.data ?? []
    if (Array.isArray(raw) && raw.length > 0) {
      liveChannels.value = raw.map((acc: any) => ({
        id: String(acc.id),
        name: acc.name || acc.display_name || acc.phone_number || 'WhatsApp Account',
        phone: acc.phone_number || undefined,
        status: acc.status || 'active',
        isLive: true,
      }))
    }
  }

  if (chatbotResult.status === 'fulfilled') {
    const settings = chatbotResult.value.data?.data?.settings ?? chatbotResult.value.data?.settings
    if (settings) {
      inheritedAI.value = {
        loaded: true,
        ai_enabled: settings.ai_enabled === true,
        ai_provider: settings.ai_provider || '',
        ai_model: settings.ai_model || '',
      }
    }
  }

  if (connectionsResult.status === 'fulfilled') {
    const conns = (connectionsResult.value.data as any)?.data?.connections ?? []
    if (Array.isArray(conns)) {
      liveConnections.value = conns
    }
  }

  if (productsResult.status === 'fulfilled') {
    const prods = (productsResult.value.data as any)?.data?.products ?? []
    if (Array.isArray(prods) && prods.length > 0) {
      liveProducts.value = prods.map((p: any) => ({
        id: p.id,
        sku: p.sku || p.external_id,
        name: p.title,
        category: p.category || 'General',
        price: Number(p.price) || 0,
        currency: p.currency || 'USD',
        stock: Number(p.inventory_qty) || 0,
        source: p.connector_key,
        syncedAt: p.synced_at ? new Date(p.synced_at).toLocaleString() : 'Synced',
      }))
    }
  }

  if (ordersResult.status === 'fulfilled') {
    const ords = (ordersResult.value.data as any)?.data?.orders ?? []
    if (Array.isArray(ords) && ords.length > 0) {
      liveOrders.value = ords.map((o: any) => ({
        id: o.order_number || o.external_id,
        customerName: o.customer_name || 'Customer',
        itemsSummary: o.items_summary || '-',
        total: Number(o.total_price) || 0,
        currency: o.currency || 'USD',
        status: o.fulfillment_status || o.financial_status || 'pending',
        trackingCode: o.tracking_number || '',
        source: o.connector_key,
        updatedAt: o.synced_at ? new Date(o.synced_at).toLocaleString() : 'Synced',
      }))
    }
  }
}

onMounted(() => {
  loadPersistedState()
  void fetchLiveWorkspaceContext()
})

function toggleAgentStatus() {
  const agent = selectedAgent.value
  agent.status = agent.status === 'active' ? 'paused' : 'active'
  toast.success(
    agent.status === 'active'
      ? t('salesAgent.toasts.activated', { name: agent.name })
      : t('salesAgent.toasts.paused', { name: agent.name }),
  )
}

function onChannelChange(channelId: string) {
  const match = channelOptions.value.find(c => c.id === channelId)
  selectedAgent.value.channelId = channelId
  selectedAgent.value.channelName = match?.name ?? 'Main Business Number'
}

function saveConfiguration() {
  if (!selectedAgent.value.name.trim()) {
    toast.error(t('salesAgent.toasts.nameRequired'))
    return
  }
  if (selectedAgent.value.aiMode === 'custom' && customApiKeyDraft.value.trim()) {
    // Write-only API key behavior: mark present and immediately clear from memory
    selectedAgent.value.hasCustomApiKey = true
    customApiKeyDraft.value = ''
  }
  persistState()
  toast.success(t('salesAgent.toasts.configSaved'))
}

function updateToolPolicy(toolKey: SalesToolKey, policy: ToolPolicy) {
  selectedAgent.value.tools[toolKey] = policy
  if (toolKey === 'prepare_order') {
    selectedAgent.value.orderApprovalRequired = policy === 'approval_required'
  }
}

function toggleOrderApprovalPolicy(enabled: boolean) {
  selectedAgent.value.orderApprovalRequired = enabled
  if (selectedAgent.value.tools.prepare_order !== 'disabled') {
    selectedAgent.value.tools.prepare_order = enabled ? 'approval_required' : 'enabled'
  }
}

function openCreateAgentDialog() {
  newAgentForm.value = {
    name: '',
    description: '',
    businessType: 'ecommerce',
    channelId: channelOptions.value[0]?.id ?? 'sample-main-business',
  }
  createDialogOpen.value = true
}

function createAgent() {
  const name = newAgentForm.value.name.trim()
  if (!name) {
    toast.error(t('salesAgent.toasts.nameRequired'))
    return
  }
  const channel = channelOptions.value.find(c => c.id === newAgentForm.value.channelId)
  const id = `agent-${Date.now()}`
  const created: SalesAgentProfile = {
    id,
    name,
    description:
      newAgentForm.value.description.trim() ||
      'Specialized virtual sales assistant configured in AI Agent Studio.',
    businessType: newAgentForm.value.businessType,
    channelId: newAgentForm.value.channelId,
    channelName: channel?.name ?? 'Main Business Number',
    status: 'paused',
    aiMode: 'inherit',
    customProvider: 'openai',
    customModel: 'gpt-4o-mini',
    hasCustomApiKey: false,
    tone: 'consultative',
    instructions:
      'Assist customers using authorized Integration Hub capabilities only. Escalate uncertain or complex requests to a human specialist.',
    workingHoursOnly: false,
    handoverOnLowConfidence: true,
    handoverKeyword: 'human, agent',
    orderApprovalRequired: true,
    tools: { ...DEFAULT_TOOL_POLICIES },
    conversationsHandled: 0,
  }
  agents.value.push(created)
  selectedAgentId.value = id
  createDialogOpen.value = false
  toast.success(t('salesAgent.toasts.agentCreated', { name }))
}

function reviewApproval(approval: SalesOrderApproval, decision: 'approved' | 'rejected') {
  if (approval.status !== 'pending') return
  const reviewer = authStore.user?.full_name || 'Workspace Reviewer'
  approval.status = decision
  approval.reviewedBy = reviewer
  approval.reviewedAt = 'Just now'

  logs.value.unshift({
    id: `LOG-${Date.now()}`,
    timestamp: new Date().toTimeString().slice(0, 8),
    agentName: approval.agentName,
    contact: approval.customerName,
    toolKey: 'request_order_approval',
    connector: approval.source,
    status: decision === 'approved' ? 'success' : 'blocked',
    durationMs: 92,
    summary:
      decision === 'approved'
        ? `Order draft ${approval.id} approved by ${reviewer} after stock revalidation (${approval.availableStock} available).`
        : `Order draft ${approval.id} rejected by ${reviewer}.`,
  })

  toast.success(
    decision === 'approved'
      ? t('salesAgent.toasts.approvalApproved', { id: approval.id })
      : t('salesAgent.toasts.approvalRejected', { id: approval.id }),
  )
}

function handleApprovalCreated(approval: SalesOrderApproval) {
  approvals.value.unshift(approval)
  selectedAgent.value.conversationsHandled += 1
}

function handleLeadCaptured(lead: SalesLeadRecord) {
  leads.value.unshift(lead)
}

function handleLogsRecorded(newLogs: SalesToolExecutionLog[]) {
  logs.value = [...newLogs, ...logs.value]
}

function resetDemoData() {
  const defaultAgents = createInitialAgents().map(agent => ({
    ...agent,
    conversationsHandled: 0,
    ...(liveChannels.value.length > 0
      ? {
          channelId: liveChannels.value[0].id,
          channelName: liveChannels.value[0].name,
        }
      : {}),
  }))
  agents.value = defaultAgents
  selectedAgentId.value = defaultAgents[0].id
  approvals.value = []
  leads.value = []
  logs.value = []
  customApiKeyDraft.value = ''
  logSearchQuery.value = ''
  leadSearchQuery.value = ''
  playgroundResetKey.value += 1
  persistState()
  toast.success(t('salesAgent.toasts.demoReset'))
}

function approvalTone(status: SalesOrderApproval['status']): 'warning' | 'success' | 'danger' {
  if (status === 'approved') return 'success'
  if (status === 'rejected') return 'danger'
  return 'warning'
}

function leadStageTone(stage: SalesLeadRecord['stage']): 'neutral' | 'info' | 'success' | 'warning' {
  if (stage === 'qualified') return 'success'
  if (stage === 'proposal') return 'info'
  if (stage === 'handed_over') return 'warning'
  return 'neutral'
}

function logTone(status: SalesToolExecutionLog['status']): 'success' | 'warning' | 'danger' {
  if (status === 'success') return 'success'
  if (status === 'approval_queued') return 'warning'
  return 'danger'
}
</script>

<template>
  <div class="flex flex-col h-full">
    <PageHeader
      :title="$t('salesAgent.title')"
      :description="$t('salesAgent.subtitle')"
      :icon="Store"
    >
      <template #actions>
        <div class="hstack gap-2 flex-wrap">
          <select
            :value="selectedAgent.id"
            :aria-label="$t('salesAgent.selectAgent')"
            class="w-auto"
            @change="selectedAgentId = ($event.target as HTMLSelectElement).value"
          >
            <option v-for="agent in agents" :key="agent.id" :value="agent.id">
              {{ agent.name }}
            </option>
          </select>

          <span
            class="badge"
            :data-status="selectedAgent.status === 'active' ? 'success' : 'warning'"
          >
            {{
              selectedAgent.status === 'active'
                ? $t('common.active')
                : $t('salesAgent.paused')
            }}
          </span>

          <button
            type="button"
            class="outline small"
            @click="toggleAgentStatus"
          >
            <Power :size="14" />
            {{
              selectedAgent.status === 'active'
                ? $t('salesAgent.pauseAgent')
                : $t('salesAgent.activateAgent')
            }}
          </button>

          <button type="button" class="small" @click="openCreateAgentDialog">
            <Plus :size="14" />
            {{ $t('salesAgent.newAgent') }}
          </button>

          <button type="button" class="outline small" @click="resetDemoData">
            <RotateCcw :size="14" />
            {{ $t('salesAgent.resetDemo') }}
          </button>

          <RouterLink to="/integrations" class="button outline small">
            <Network :size="14" />
            {{ $t('salesAgent.manageIntegrations') }}
          </RouterLink>
        </div>
      </template>
    </PageHeader>

    <div class="flex-1 scroll-y p-4">
      <div class="container vstack gap-6">
        <!-- Prototype / Live Data Boundary Notice -->
        <div role="alert" data-variant="warning" class="hstack gap-2">
          <Info :size="16" />
          <span>
            <strong>{{ $t('salesAgent.prototypeNoticeTitle') }}</strong>
            {{ $t('salesAgent.prototypeNoticeDesc') }}
          </span>
        </div>

        <!-- Summary Stats -->
        <div class="stat-grid">
          <article
            v-for="card in statCards"
            :key="card.key"
            class="card vstack"
            data-widget="number"
          >
            <header class="hstack justify-between">
              <h4>{{ card.title }}</h4>
              <span class="badge" data-label>{{ $t('salesAgent.sampleBadge') }}</span>
            </header>
            <p data-widget-value>{{ card.value.toLocaleString() }}</p>
          </article>
        </div>

        <!-- Studio Tabs -->
        <ot-tabs>
          <div role="tablist">
            <button type="button" role="tab">
              <Settings :size="16" />
              {{ $t('salesAgent.tabs.configuration') }}
            </button>
            <button type="button" role="tab">
              <Layers :size="16" />
              {{ $t('salesAgent.tabs.capabilities') }}
            </button>
            <button type="button" role="tab">
              <Sparkles :size="16" />
              {{ $t('salesAgent.tabs.playground') }}
            </button>
            <button type="button" role="tab">
              <ShieldCheck :size="16" />
              {{ $t('salesAgent.tabs.approvalsAndLeads') }}
              <span v-if="pendingApprovalsCount > 0" class="badge" data-status="warning">
                {{ pendingApprovalsCount }}
              </span>
            </button>
            <button type="button" role="tab">
              <Clock :size="16" />
              {{ $t('salesAgent.tabs.logs') }}
            </button>
          </div>

          <!-- 1. Configuration Tab -->
          <div role="tabpanel">
            <div class="row">
              <article class="card vstack gap-4 col-7">
                <header class="hstack justify-between">
                  <h3>{{ $t('salesAgent.config.profileTitle') }}</h3>
                  <span class="badge" :data-status="selectedAgent.status === 'active' ? 'success' : 'warning'">
                    {{ selectedAgent.status === 'active' ? $t('common.active') : $t('salesAgent.paused') }}
                  </span>
                </header>

                <div class="row">
                  <div class="col-6">
                    <label data-field>
                      {{ $t('salesAgent.config.agentName') }}
                      <input v-model="selectedAgent.name" type="text" />
                    </label>
                  </div>
                  <div class="col-6">
                    <label data-field>
                      {{ $t('salesAgent.config.businessType') }}
                      <select v-model="selectedAgent.businessType">
                        <option value="ecommerce">{{ $t('salesAgent.businessTypes.ecommerce') }}</option>
                        <option value="retail">{{ $t('salesAgent.businessTypes.retail') }}</option>
                        <option value="b2b">{{ $t('salesAgent.businessTypes.b2b') }}</option>
                        <option value="services">{{ $t('salesAgent.businessTypes.services') }}</option>
                        <option value="custom">{{ $t('salesAgent.businessTypes.custom') }}</option>
                      </select>
                    </label>
                  </div>
                </div>

                <label data-field>
                  {{ $t('common.description') }}
                  <textarea v-model="selectedAgent.description" rows="2" />
                </label>

                <hr>

                <div class="row">
                  <div class="col-6">
                    <label data-field>
                      <span class="hstack justify-between">
                        <span>{{ $t('salesAgent.config.channel') }}</span>
                        <span class="badge" :data-status="liveChannels.length > 0 ? 'success' : 'neutral'">
                          {{ liveChannels.length > 0 ? $t('salesAgent.liveBadge') : $t('salesAgent.sampleBadge') }}
                        </span>
                      </span>
                      <select
                        :value="selectedAgent.channelId"
                        @change="onChannelChange(($event.target as HTMLSelectElement).value)"
                      >
                        <option v-for="ch in channelOptions" :key="ch.id" :value="ch.id">
                          {{ ch.name }}{{ ch.phone ? ` (${ch.phone})` : '' }}
                        </option>
                      </select>
                      <small data-hint>{{ $t('salesAgent.config.channelHint') }}</small>
                    </label>
                  </div>

                  <div class="col-6">
                    <label data-field>
                      {{ $t('salesAgent.config.tone') }}
                      <select v-model="selectedAgent.tone">
                        <option value="consultative">{{ $t('salesAgent.tones.consultative') }}</option>
                        <option value="friendly">{{ $t('salesAgent.tones.friendly') }}</option>
                        <option value="concise">{{ $t('salesAgent.tones.concise') }}</option>
                        <option value="formal">{{ $t('salesAgent.tones.formal') }}</option>
                      </select>
                    </label>
                  </div>
                </div>

                <label data-field>
                  {{ $t('salesAgent.config.instructions') }}
                  <textarea v-model="selectedAgent.instructions" rows="3" />
                </label>

                <div class="hstack justify-end">
                  <button type="button" @click="saveConfiguration">
                    {{ $t('common.save') }}
                  </button>
                </div>
              </article>

              <!-- AI Provider & Routing Policy -->
              <article class="card vstack gap-4 col-5">
                <header>
                  <h3>{{ $t('salesAgent.config.aiAndRoutingTitle') }}</h3>
                </header>

                <label data-field>
                  {{ $t('salesAgent.config.aiMode') }}
                  <select v-model="selectedAgent.aiMode">
                    <option value="inherit">{{ $t('salesAgent.config.inheritAi') }}</option>
                    <option value="custom">{{ $t('salesAgent.config.customAi') }}</option>
                  </select>
                </label>

                <article
                  v-if="selectedAgent.aiMode === 'inherit'"
                  class="card vstack gap-2"
                >
                  <div class="hstack justify-between">
                    <strong>{{ $t('salesAgent.config.inheritedPreview') }}</strong>
                    <span class="badge" :data-status="inheritedAI.loaded ? 'success' : 'neutral'">
                      {{ inheritedAI.loaded ? $t('salesAgent.liveBadge') : $t('salesAgent.sampleBadge') }}
                    </span>
                  </div>
                  <small class="text-light">
                    <template v-if="inheritedAI.loaded && inheritedAI.ai_enabled">
                      {{ inheritedAI.ai_provider || 'Configured provider' }} · {{ inheritedAI.ai_model || 'Default model' }}
                    </template>
                    <template v-else-if="inheritedAI.loaded">
                      {{ $t('salesAgent.config.chatbotAiDisabled') }}
                    </template>
                    <template v-else>
                      {{ $t('salesAgent.config.chatbotAiFallback') }}
                    </template>
                  </small>
                </article>

                <div v-else class="vstack gap-3">
                  <div class="row">
                    <div class="col-6">
                      <label data-field>
                        {{ $t('chatbotSettings.aiProvider') }}
                        <select v-model="selectedAgent.customProvider">
                          <option v-for="p in aiProviders" :key="p.value" :value="p.value">
                            {{ p.label }}
                          </option>
                        </select>
                      </label>
                    </div>
                    <div class="col-6">
                      <label data-field>
                        {{ $t('chatbotSettings.model') }}
                        <select v-model="selectedAgent.customModel">
                          <option v-for="m in availableCustomModels" :key="m" :value="m">
                            {{ m }}
                          </option>
                        </select>
                      </label>
                    </div>
                  </div>
                  <label data-field>
                    {{ $t('chatbotSettings.apiKey') }}
                    <input
                      v-model="customApiKeyDraft"
                      type="password"
                      autocomplete="off"
                      :placeholder="
                        selectedAgent.hasCustomApiKey
                          ? $t('salesAgent.config.apiKeyStoredPlaceholder')
                          : $t('chatbotSettings.apiKeyPlaceholder')
                      "
                    />
                    <small data-hint>{{ $t('salesAgent.config.apiKeyHint') }}</small>
                  </label>
                </div>

                <hr>

                <label data-field>
                  <span class="hstack justify-between">
                    <span>{{ $t('salesAgent.config.orderApprovalRequired') }}</span>
                    <input
                      type="checkbox"
                      role="switch"
                      :checked="selectedAgent.orderApprovalRequired"
                      @change="toggleOrderApprovalPolicy(($event.target as HTMLInputElement).checked)"
                    />
                  </span>
                  <small data-hint>{{ $t('salesAgent.config.orderApprovalHint') }}</small>
                </label>

                <label data-field>
                  <span class="hstack justify-between">
                    <span>{{ $t('salesAgent.config.handoverLowConfidence') }}</span>
                    <input v-model="selectedAgent.handoverOnLowConfidence" type="checkbox" role="switch" />
                  </span>
                </label>

                <label data-field>
                  <span class="hstack justify-between">
                    <span>{{ $t('salesAgent.config.workingHoursOnly') }}</span>
                    <input v-model="selectedAgent.workingHoursOnly" type="checkbox" role="switch" />
                  </span>
                </label>

                <article class="card vstack gap-2">
                  <strong>{{ $t('salesAgent.config.routingOrderTitle') }}</strong>
                  <ol data-steps>
                    <li><span>{{ $t('salesAgent.config.routingStep1') }}</span></li>
                    <li><strong>{{ $t('salesAgent.config.routingStep2') }}</strong></li>
                    <li><span>{{ $t('salesAgent.config.routingStep3') }}</span></li>
                    <li><span>{{ $t('salesAgent.config.routingStep4') }}</span></li>
                  </ol>
                </article>
              </article>
            </div>
          </div>

          <!-- 2. Capabilities & Tools Tab -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header class="hstack justify-between flex-wrap gap-2">
                <div>
                  <h3>{{ $t('salesAgent.tools.title') }}</h3>
                  <small class="text-light">{{ $t('salesAgent.tools.subtitle') }}</small>
                </div>
                <div class="hstack gap-2 flex-wrap">
                  <span
                    v-for="conn in liveConnections"
                    :key="conn.id"
                    class="badge"
                    :data-status="conn.status === 'active' ? 'success' : 'warning'"
                  >
                    {{ conn.display_name }} ({{ conn.status }})
                  </span>
                  <RouterLink to="/integrations" class="button outline small">
                    <Network :size="14" />
                    {{ $t('salesAgent.manageIntegrations') }}
                  </RouterLink>
                  <span class="badge" data-status="info">{{ $t('salesAgent.tools.leastPrivilege') }}</span>
                </div>
              </header>

              <div role="alert" class="hstack gap-2">
                <AlertTriangle :size="16" />
                <small>{{ $t('salesAgent.tools.safetyBanner') }}</small>
              </div>

              <div class="scroll-x">
                <table data-stack>
                  <thead>
                    <tr>
                      <th>{{ $t('salesAgent.tools.capability') }}</th>
                      <th>{{ $t('salesAgent.tools.toolKey') }}</th>
                      <th>{{ $t('salesAgent.tools.connector') }}</th>
                      <th>{{ $t('common.description') }}</th>
                      <th>{{ $t('salesAgent.tools.policy') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="tool in INITIAL_TOOL_CATALOG" :key="tool.key">
                      <td :data-label="$t('salesAgent.tools.capability')">
                        <strong>{{ tool.label }}</strong>
                      </td>
                      <td :data-label="$t('salesAgent.tools.toolKey')">
                        <code>{{ tool.key }}</code>
                      </td>
                      <td :data-label="$t('salesAgent.tools.connector')">
                        <span class="badge" data-label>{{ tool.connector }}</span>
                      </td>
                      <td :data-label="$t('common.description')">
                        <small class="text-light">{{ tool.description }}</small>
                      </td>
                      <td :data-label="$t('salesAgent.tools.policy')">
                        <select
                          :value="selectedAgent.tools[tool.key]"
                          :aria-label="tool.label"
                          @change="updateToolPolicy(tool.key, ($event.target as HTMLSelectElement).value as ToolPolicy)"
                        >
                          <option value="enabled">{{ $t('common.enabled') }}</option>
                          <option v-if="tool.supportsApprovalGate" value="approval_required">
                            {{ $t('salesAgent.tools.approvalRequired') }}
                          </option>
                          <option value="disabled">{{ $t('common.disabled') }}</option>
                        </select>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </article>
          </div>

          <!-- 3. Test Playground Tab -->
          <div role="tabpanel">
            <SalesAgentPlayground
              :key="playgroundResetKey"
              :agent="selectedAgent"
              :live-products="liveProducts"
              :live-orders="liveOrders"
              @approval-created="handleApprovalCreated"
              @lead-captured="handleLeadCaptured"
              @logs-recorded="handleLogsRecorded"
            />
          </div>

          <!-- 4. Approvals & Leads Tab -->
          <div role="tabpanel">
            <div class="vstack gap-6">
              <!-- Order Approvals Queue -->
              <article class="card vstack gap-4">
                <header class="hstack justify-between flex-wrap gap-2">
                  <div>
                    <h3>{{ $t('salesAgent.approvals.title') }}</h3>
                    <small class="text-light">{{ $t('salesAgent.approvals.subtitle') }}</small>
                  </div>
                  <span class="badge" data-label>{{ $t('salesAgent.sampleBadge') }}</span>
                </header>

                <div v-if="approvals.length === 0" data-empty>
                  <strong>{{ $t('salesAgent.approvals.emptyTitle') }}</strong>
                  <span>{{ $t('salesAgent.approvals.emptyDesc') }}</span>
                </div>

                <div v-else class="scroll-x">
                  <table data-stack>
                    <thead>
                      <tr>
                        <th>ID</th>
                        <th>{{ $t('salesAgent.approvals.customer') }}</th>
                        <th>{{ $t('salesAgent.approvals.items') }}</th>
                        <th>{{ $t('salesAgent.approvals.total') }}</th>
                        <th>{{ $t('salesAgent.approvals.revalidation') }}</th>
                        <th>{{ $t('common.status') }}</th>
                        <th class="align-right">{{ $t('common.actions') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="item in approvals" :key="item.id">
                        <td data-label="ID"><code>{{ item.id }}</code></td>
                        <td :data-label="$t('salesAgent.approvals.customer')">
                          <div class="vstack">
                            <strong>{{ item.customerName }}</strong>
                            <small class="text-light">{{ item.customerPhone }}</small>
                          </div>
                        </td>
                        <td :data-label="$t('salesAgent.approvals.items')">
                          {{ item.itemsSummary }}
                        </td>
                        <td :data-label="$t('salesAgent.approvals.total')">
                          <strong>${{ item.total }} {{ item.currency }}</strong>
                        </td>
                        <td :data-label="$t('salesAgent.approvals.revalidation')">
                          <span class="badge" :data-status="item.stockVerified ? 'success' : 'danger'">
                            {{
                              item.stockVerified
                                ? $t('salesAgent.approvals.stockOk', { count: item.availableStock })
                                : $t('salesAgent.approvals.stockLow')
                            }}
                          </span>
                        </td>
                        <td :data-label="$t('common.status')">
                          <span class="badge" :data-status="approvalTone(item.status)">
                            {{ item.status }}
                          </span>
                        </td>
                        <td :data-label="$t('common.actions')" class="align-right">
                          <div v-if="item.status === 'pending'" class="hstack justify-end gap-2">
                            <button
                              type="button"
                              class="small"
                              @click="reviewApproval(item, 'approved')"
                            >
                              <CheckCircle2 :size="14" />
                              {{ $t('salesAgent.approvals.approve') }}
                            </button>
                            <button
                              type="button"
                              class="outline small"
                              data-variant="danger"
                              @click="reviewApproval(item, 'rejected')"
                            >
                              <XCircle :size="14" />
                              {{ $t('salesAgent.approvals.reject') }}
                            </button>
                          </div>
                          <small v-else class="text-light">
                            {{ item.reviewedBy }} · {{ item.reviewedAt }}
                          </small>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </article>

              <!-- Captured Leads -->
              <article class="card vstack gap-4">
                <header class="hstack justify-between flex-wrap gap-2">
                  <div>
                    <h3>{{ $t('salesAgent.leads.title') }}</h3>
                    <small class="text-light">{{ $t('salesAgent.leads.subtitle') }}</small>
                  </div>
                  <SearchInput
                    v-model="leadSearchQuery"
                    :placeholder="$t('salesAgent.leads.searchPlaceholder')"
                  />
                </header>

                <DataTable
                  :items="filteredLeads"
                  :columns="leadColumns"
                  :empty-icon="Users"
                  :empty-title="$t('salesAgent.leads.emptyTitle')"
                  :empty-description="$t('salesAgent.leads.emptyDesc')"
                  :page-size="10"
                  item-name="leads"
                >
                  <template #cell-contactName="{ item }">
                    <div class="vstack">
                      <strong>{{ item.contactName }}</strong>
                      <small class="text-light">{{ item.phone }}</small>
                    </div>
                  </template>
                  <template #cell-stage="{ item }">
                    <span class="badge" :data-status="leadStageTone(item.stage)">
                      {{ item.stage }}
                    </span>
                  </template>
                </DataTable>
              </article>
            </div>
          </div>

          <!-- 5. Execution Logs Tab -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <div data-toolbar>
                <div class="hstack gap-2">
                  <TrendingUp :size="16" />
                  <strong>{{ $t('salesAgent.logs.title') }}</strong>
                  <span class="badge" data-label>{{ $t('salesAgent.sampleBadge') }}</span>
                </div>
                <SearchInput
                  v-model="logSearchQuery"
                  :placeholder="$t('salesAgent.logs.searchPlaceholder')"
                />
              </div>

              <DataTable
                :items="filteredLogs"
                :columns="logColumns"
                :empty-icon="Clock"
                :empty-title="$t('salesAgent.logs.emptyTitle')"
                :empty-description="$t('salesAgent.logs.emptyDesc')"
                :page-size="10"
                item-name="logs"
              >
                <template #cell-toolKey="{ item }">
                  <code>{{ item.toolKey }}</code>
                </template>
                <template #cell-status="{ item }">
                  <span class="badge" :data-status="logTone(item.status)">
                    {{ item.status }}
                  </span>
                </template>
                <template #cell-durationMs="{ item }">
                  {{ item.durationMs }} ms
                </template>
              </DataTable>
            </article>
          </div>
        </ot-tabs>
      </div>
    </div>

    <!-- Create Agent Modal -->
    <Modal
      v-model:open="createDialogOpen"
      :title="$t('salesAgent.createDialog.title')"
      :description="$t('salesAgent.createDialog.description')"
    >
      <form class="vstack gap-3" @submit.prevent="createAgent">
        <label data-field>
          {{ $t('salesAgent.config.agentName') }}
          <input
            v-model="newAgentForm.name"
            type="text"
            :placeholder="$t('salesAgent.createDialog.namePlaceholder')"
            required
          />
        </label>

        <label data-field>
          {{ $t('salesAgent.config.businessType') }}
          <select v-model="newAgentForm.businessType">
            <option value="ecommerce">{{ $t('salesAgent.businessTypes.ecommerce') }}</option>
            <option value="retail">{{ $t('salesAgent.businessTypes.retail') }}</option>
            <option value="b2b">{{ $t('salesAgent.businessTypes.b2b') }}</option>
            <option value="services">{{ $t('salesAgent.businessTypes.services') }}</option>
            <option value="custom">{{ $t('salesAgent.businessTypes.custom') }}</option>
          </select>
        </label>

        <label data-field>
          {{ $t('salesAgent.config.channel') }}
          <select v-model="newAgentForm.channelId">
            <option v-for="ch in channelOptions" :key="ch.id" :value="ch.id">
              {{ ch.name }}{{ ch.phone ? ` (${ch.phone})` : '' }}
            </option>
          </select>
        </label>

        <label data-field>
          {{ $t('common.description') }}
          <textarea
            v-model="newAgentForm.description"
            rows="2"
            :placeholder="$t('salesAgent.createDialog.descPlaceholder')"
          />
        </label>
      </form>

      <template #footer>
        <button type="button" class="outline" @click="createDialogOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button type="button" @click="createAgent">
          {{ $t('common.create') }}
        </button>
      </template>
    </Modal>
  </div>
</template>
