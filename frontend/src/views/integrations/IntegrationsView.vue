<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  PageHeader,
  DataTable,
  SearchInput,
  ConfirmDialog,
  ErrorState,
  type Column,
} from '@/components/shared'
import Modal from '@/components/oat/Modal.vue'
import {
  integrationsService,
  type ConnectorDefinition,
  type IntegrationConnection,
  type IntegrationSyncJob,
  type IntegrationProduct,
  type IntegrationOrder,
} from '@/services/api'
import { toast } from '@/lib/toast'
import { getErrorMessage } from '@/lib/api-utils'
import {
  Network,
  Plus,
  RefreshCw,
  CheckCircle2,
  Trash2,
  Settings,
  Store,
  ShieldCheck,
  Zap,
  Layers,
  Play,
  Pause,
  AlertTriangle,
} from '@/lib/icons'

const { t } = useI18n()

const WHATS_MATE_MODULES = [
  { key: 'sales_agent', label: 'AI Sales Agent' },
  { key: 'chatbot', label: 'Chatbot' },
  { key: 'crm', label: 'CRM & Leads' },
  { key: 'campaigns', label: 'Campaigns' },
  { key: 'analytics', label: 'Analytics' },
  { key: 'order_management', label: 'Order Management' },
]

const connectors = ref<ConnectorDefinition[]>([])
const connections = ref<IntegrationConnection[]>([])
const products = ref<IntegrationProduct[]>([])
const orders = ref<IntegrationOrder[]>([])
const syncJobs = ref<IntegrationSyncJob[]>([])

const isLoading = ref(true)
const loadError = ref<string | null>(null)
const catalogueSearch = ref('')
const categoryFilter = ref<string>('all')

const testingId = ref<string | null>(null)
const syncingId = ref<string | null>(null)
const selectedJobConnId = ref<string>('')

// Connect modal state
const connectModalOpen = ref(false)
const activeConnector = ref<ConnectorDefinition | null>(null)
const connectForm = ref<{
  display_name: string
  base_url: string
  api_version: string
  credentials: Record<string, string>
  capabilities: string[]
  testOnSave: boolean
}>({
  display_name: '',
  base_url: '',
  api_version: '',
  credentials: {},
  capabilities: [],
  testOnSave: true,
})
const isSubmittingConnect = ref(false)

// Configure module access modal state
const accessModalOpen = ref(false)
const editingConnection = ref<IntegrationConnection | null>(null)
const editingModuleAccess = ref<Record<string, string[]>>({})
const isSavingAccess = ref(false)

// Disconnect confirm dialog
const deleteDialogOpen = ref(false)
const connectionToDelete = ref<IntegrationConnection | null>(null)
const isDeleting = ref(false)

const categories = computed(() => [
  { value: 'all', label: t('common.all') },
  { value: 'ecommerce', label: 'E-commerce' },
  { value: 'erp', label: 'ERP' },
  { value: 'crm', label: 'CRM' },
  { value: 'developer', label: 'Developer' },
  { value: 'payments', label: 'Payments' },
])

const filteredConnectors = computed(() => {
  const q = catalogueSearch.value.trim().toLowerCase()
  return connectors.value.filter(c => {
    const catMatch = categoryFilter.value === 'all' || c.category === categoryFilter.value
    const textMatch =
      !q ||
      c.name.toLowerCase().includes(q) ||
      c.description.toLowerCase().includes(q) ||
      c.capabilities.some(cap => cap.toLowerCase().includes(q))
    return catMatch && textMatch
  })
})

const activeConnectionsCount = computed(
  () => connections.value.filter(c => c.status === 'active').length,
)

const productColumns = computed<Column<IntegrationProduct>[]>(() => [
  { key: 'sku', label: 'SKU', sortable: true },
  { key: 'title', label: t('common.name'), sortable: true },
  { key: 'category', label: t('integrations.category'), sortable: true },
  { key: 'price', label: t('integrations.price') },
  { key: 'inventory_qty', label: t('integrations.stock'), sortable: true },
  { key: 'connector_key', label: t('integrations.source') },
])

const orderColumns = computed<Column<IntegrationOrder>[]>(() => [
  { key: 'order_number', label: t('integrations.orderNumber'), sortable: true },
  { key: 'customer_name', label: t('integrations.customer'), sortable: true },
  { key: 'items_summary', label: t('integrations.items') },
  { key: 'total_price', label: t('integrations.total') },
  { key: 'fulfillment_status', label: t('integrations.fulfillment') },
  { key: 'tracking_number', label: t('integrations.tracking') },
])

async function loadAll() {
  isLoading.value = true
  loadError.value = null
  try {
    const [connectorsRes, connectionsRes, productsRes, ordersRes] = await Promise.all([
      integrationsService.listConnectors(),
      integrationsService.listConnections(),
      integrationsService.listNormalizedProducts(),
      integrationsService.listNormalizedOrders(),
    ])
    connectors.value = (connectorsRes.data as any).data?.connectors ?? []
    connections.value = (connectionsRes.data as any).data?.connections ?? []
    products.value = (productsRes.data as any).data?.products ?? []
    orders.value = (ordersRes.data as any).data?.orders ?? []

    if (connections.value.length > 0 && !selectedJobConnId.value) {
      selectedJobConnId.value = connections.value[0].id
      await loadSyncJobs(selectedJobConnId.value)
    }
  } catch (err: any) {
    loadError.value = getErrorMessage(err, t('integrations.loadError'))
  } finally {
    isLoading.value = false
  }
}

async function loadSyncJobs(connectionId: string) {
  if (!connectionId) {
    syncJobs.value = []
    return
  }
  try {
    const res = await integrationsService.listSyncJobs(connectionId)
    syncJobs.value = (res.data as any).data?.sync_jobs ?? []
  } catch {
    syncJobs.value = []
  }
}

onMounted(loadAll)

function openConnectModal(connector: ConnectorDefinition) {
  activeConnector.value = connector
  const creds: Record<string, string> = {}
  for (const field of connector.fields) {
    if (field.key !== 'base_url' && field.key !== 'api_version') {
      creds[field.key] = ''
    }
  }
  connectForm.value = {
    display_name: connector.name,
    base_url: connector.default_base_url || '',
    api_version: connector.default_api_version || '',
    credentials: creds,
    capabilities: [...connector.capabilities],
    testOnSave: true,
  }
  connectModalOpen.value = true
}

function toggleConnectCapability(cap: string) {
  const idx = connectForm.value.capabilities.indexOf(cap)
  if (idx === -1) connectForm.value.capabilities.push(cap)
  else connectForm.value.capabilities.splice(idx, 1)
}

async function submitConnect() {
  if (!activeConnector.value) return
  isSubmittingConnect.value = true
  try {
    const res = await integrationsService.createConnection({
      connector_key: activeConnector.value.key,
      display_name: connectForm.value.display_name,
      base_url: connectForm.value.base_url,
      api_version: connectForm.value.api_version,
      credentials: connectForm.value.credentials,
      capabilities: connectForm.value.capabilities,
    })
    const created: IntegrationConnection = (res.data as any).data.connection
    connections.value.unshift(created)
    selectedJobConnId.value = created.id
    connectModalOpen.value = false
    toast.success(t('integrations.toasts.created', { name: created.display_name }))

    if (connectForm.value.testOnSave) {
      await handleTestConnection(created)
    }
  } catch (err: any) {
    toast.error(getErrorMessage(err, t('integrations.toasts.createFailed')))
  } finally {
    isSubmittingConnect.value = false
  }
}

async function handleTestConnection(conn: IntegrationConnection) {
  testingId.value = conn.id
  try {
    const res = await integrationsService.testConnection(conn.id)
    const updated = (res.data as any).data?.connection
    const result = (res.data as any).data?.result
    if (updated) {
      replaceConnection(updated)
    }
    toast.success(result?.message || t('integrations.toasts.testSuccess'))
  } catch (err: any) {
    const updated = err?.response?.data?.data?.connection
    if (updated) {
      replaceConnection(updated)
    }
    toast.error(getErrorMessage(err, t('integrations.toasts.testFailed')))
  } finally {
    testingId.value = null
  }
}

async function handleSyncConnection(conn: IntegrationConnection) {
  syncingId.value = conn.id
  try {
    const res = await integrationsService.syncConnection(conn.id)
    const data = (res.data as any).data
    if (data?.connection) {
      replaceConnection(data.connection)
    }
    toast.success(
      t('integrations.toasts.syncSuccess', {
        products: data?.products_synced ?? 0,
        orders: data?.orders_synced ?? 0,
      }),
    )
    const [productsRes, ordersRes] = await Promise.all([
      integrationsService.listNormalizedProducts(),
      integrationsService.listNormalizedOrders(),
    ])
    products.value = (productsRes.data as any).data?.products ?? []
    orders.value = (ordersRes.data as any).data?.orders ?? []
    await loadSyncJobs(conn.id)
  } catch (err: any) {
    const updated = err?.response?.data?.data?.connection
    if (updated) replaceConnection(updated)
    toast.error(getErrorMessage(err, t('integrations.toasts.syncFailed')))
    await loadSyncJobs(conn.id)
  } finally {
    syncingId.value = null
  }
}

async function togglePause(conn: IntegrationConnection) {
  const nextStatus = conn.status === 'paused' ? 'active' : 'paused'
  try {
    const res = await integrationsService.updateConnection(conn.id, { status: nextStatus })
    const updated = (res.data as any).data?.connection
    if (updated) replaceConnection(updated)
    toast.success(
      nextStatus === 'paused'
        ? t('integrations.toasts.paused', { name: conn.display_name })
        : t('integrations.toasts.resumed', { name: conn.display_name }),
    )
  } catch (err: any) {
    toast.error(getErrorMessage(err, t('common.failedUpdate', { resource: conn.display_name })))
  }
}

function openAccessModal(conn: IntegrationConnection) {
  editingConnection.value = conn
  const copy: Record<string, string[]> = {}
  for (const mod of WHATS_MATE_MODULES) {
    copy[mod.key] = [...(conn.module_access?.[mod.key] ?? [])]
  }
  editingModuleAccess.value = copy
  accessModalOpen.value = true
}

function toggleModuleCap(modKey: string, cap: string) {
  const list = editingModuleAccess.value[modKey] ?? []
  const idx = list.indexOf(cap)
  if (idx === -1) list.push(cap)
  else list.splice(idx, 1)
  editingModuleAccess.value[modKey] = list
}

async function saveModuleAccess() {
  if (!editingConnection.value) return
  isSavingAccess.value = true
  try {
    const res = await integrationsService.updateConnection(editingConnection.value.id, {
      module_access: editingModuleAccess.value,
    })
    const updated = (res.data as any).data?.connection
    if (updated) replaceConnection(updated)
    accessModalOpen.value = false
    toast.success(t('integrations.toasts.accessSaved'))
  } catch (err: any) {
    toast.error(getErrorMessage(err, t('common.failedSave', { resource: editingConnection.value.display_name })))
  } finally {
    isSavingAccess.value = false
  }
}

function confirmDisconnect(conn: IntegrationConnection) {
  connectionToDelete.value = conn
  deleteDialogOpen.value = true
}

async function disconnectConfirmed() {
  if (!connectionToDelete.value) return
  isDeleting.value = true
  try {
    await integrationsService.deleteConnection(connectionToDelete.value.id)
    connections.value = connections.value.filter(c => c.id !== connectionToDelete.value!.id)
    deleteDialogOpen.value = false
    toast.success(t('integrations.toasts.disconnected', { name: connectionToDelete.value.display_name }))
    const [productsRes, ordersRes] = await Promise.all([
      integrationsService.listNormalizedProducts(),
      integrationsService.listNormalizedOrders(),
    ])
    products.value = (productsRes.data as any).data?.products ?? []
    orders.value = (ordersRes.data as any).data?.orders ?? []
  } catch (err: any) {
    toast.error(getErrorMessage(err, t('common.failedDelete', { resource: connectionToDelete.value.display_name })))
  } finally {
    isDeleting.value = false
  }
}

function replaceConnection(updated: IntegrationConnection) {
  const idx = connections.value.findIndex(c => c.id === updated.id)
  if (idx !== -1) connections.value[idx] = updated
}

function statusTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'active') return 'success'
  if (status === 'pending' || status === 'paused') return 'warning'
  if (status === 'error') return 'danger'
  return 'neutral'
}

function formatTime(iso?: string) {
  if (!iso) return t('integrations.neverSynced')
  return new Date(iso).toLocaleString()
}
</script>

<template>
  <div class="flex flex-col h-full">
    <PageHeader
      :title="$t('integrations.title')"
      :description="$t('integrations.subtitle')"
      :icon="Network"
    >
      <template #actions>
        <div class="hstack gap-2">
          <RouterLink to="/sales-agent" class="button outline small">
            <Store :size="14" />
            {{ $t('integrations.openSalesAgent') }}
          </RouterLink>
          <button type="button" class="outline small" @click="loadAll">
            <RefreshCw :size="14" />
            {{ $t('common.refresh') }}
          </button>
        </div>
      </template>
    </PageHeader>

    <ErrorState
      v-if="loadError && !isLoading"
      :title="$t('common.loadErrorTitle')"
      :description="loadError"
      :retry-label="$t('common.retry')"
      class="flex-1"
      @retry="loadAll"
    />

    <div v-else class="flex-1 scroll-y p-4">
      <div class="container vstack gap-6">
        <!-- Summary Metrics -->
        <div class="stat-grid">
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('integrations.stats.connectedSystems') }}</h4></header>
            <p data-widget-value>{{ connections.length }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('integrations.stats.activeConnections') }}</h4></header>
            <p data-widget-value>{{ activeConnectionsCount }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('integrations.stats.syncedProducts') }}</h4></header>
            <p data-widget-value>{{ products.length }}</p>
          </article>
          <article class="card vstack" data-widget="number">
            <header><h4>{{ $t('integrations.stats.syncedOrders') }}</h4></header>
            <p data-widget-value>{{ orders.length }}</p>
          </article>
        </div>

        <ot-tabs>
          <div role="tablist">
            <button type="button" role="tab">
              <Zap :size="16" />
              {{ $t('integrations.tabs.connections') }}
            </button>
            <button type="button" role="tab">
              <Plus :size="16" />
              {{ $t('integrations.tabs.catalogue') }}
            </button>
            <button type="button" role="tab">
              <ShieldCheck :size="16" />
              {{ $t('integrations.tabs.moduleAccess') }}
            </button>
            <button type="button" role="tab">
              <Layers :size="16" />
              {{ $t('integrations.tabs.syncedData') }}
            </button>
          </div>

          <!-- 1. Connected Systems -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header class="hstack justify-between flex-wrap gap-2">
                <div>
                  <h3>{{ $t('integrations.connectionsTitle') }}</h3>
                  <small class="text-light">{{ $t('integrations.connectionsSubtitle') }}</small>
                </div>
              </header>

              <div v-if="connections.length === 0" data-empty>
                <strong>{{ $t('integrations.emptyTitle') }}</strong>
                <span>{{ $t('integrations.emptyDesc') }}</span>
              </div>

              <div v-else class="vstack gap-3">
                <article
                  v-for="conn in connections"
                  :key="conn.id"
                  class="card vstack gap-3"
                >
                  <div class="hstack justify-between flex-wrap gap-3">
                    <div class="vstack">
                      <div class="hstack gap-2 flex-wrap">
                        <strong>{{ conn.display_name }}</strong>
                        <span class="badge" data-label>{{ conn.connector_key }}</span>
                        <span class="badge" :data-status="statusTone(conn.status)">
                          {{ conn.status }}
                        </span>
                      </div>
                      <small class="text-light">
                        {{ conn.base_url }}
                        <template v-if="conn.external_account_id"> · {{ conn.external_account_id }}</template>
                        · {{ $t('integrations.lastSync') }}: {{ formatTime(conn.last_sync_at) }}
                      </small>
                    </div>

                    <div class="hstack gap-2 flex-wrap">
                      <button
                        type="button"
                        class="outline small"
                        :disabled="testingId === conn.id"
                        :aria-busy="testingId === conn.id"
                        @click="handleTestConnection(conn)"
                      >
                        <CheckCircle2 :size="14" />
                        {{ $t('integrations.test') }}
                      </button>

                      <button
                        v-if="conn.connector_key === 'shopify' || conn.connector_key === 'woocommerce'"
                        type="button"
                        class="small"
                        :disabled="syncingId === conn.id"
                        :aria-busy="syncingId === conn.id"
                        @click="handleSyncConnection(conn)"
                      >
                        <RefreshCw :size="14" />
                        {{ $t('integrations.syncNow') }}
                      </button>

                      <button
                        type="button"
                        class="outline small"
                        @click="openAccessModal(conn)"
                      >
                        <Settings :size="14" />
                        {{ $t('integrations.moduleGrants') }}
                      </button>

                      <button
                        type="button"
                        class="outline small"
                        @click="togglePause(conn)"
                      >
                        <Pause v-if="conn.status !== 'paused'" :size="14" />
                        <Play v-else :size="14" />
                        {{ conn.status === 'paused' ? $t('integrations.resume') : $t('integrations.pause') }}
                      </button>

                      <button
                        type="button"
                        class="outline small"
                        data-variant="danger"
                        @click="confirmDisconnect(conn)"
                      >
                        <Trash2 :size="14" />
                        {{ $t('integrations.disconnect') }}
                      </button>
                    </div>
                  </div>

                  <div v-if="conn.last_error" role="alert" data-variant="danger" class="hstack gap-2">
                    <AlertTriangle :size="16" />
                    <small>{{ conn.last_error }}</small>
                  </div>

                  <div class="hstack gap-2 flex-wrap">
                    <small class="text-light">{{ $t('integrations.capabilities') }}:</small>
                    <span v-for="cap in conn.capabilities" :key="cap" class="badge" data-label>
                      {{ cap }}
                    </span>
                  </div>
                </article>
              </div>
            </article>
          </div>

          <!-- 2. Connector Catalogue -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <div data-toolbar>
                <div class="hstack gap-2 flex-wrap">
                  <button
                    v-for="cat in categories"
                    :key="cat.value"
                    type="button"
                    class="small"
                    :class="categoryFilter === cat.value ? undefined : 'outline'"
                    @click="categoryFilter = cat.value"
                  >
                    {{ cat.label }}
                  </button>
                </div>
                <SearchInput v-model="catalogueSearch" :placeholder="$t('integrations.searchCatalogue')" />
              </div>

              <div class="row">
                <div
                  v-for="connector in filteredConnectors"
                  :key="connector.key"
                  class="col-4"
                >
                  <article class="card vstack gap-3 h-full">
                    <header class="hstack justify-between">
                      <strong>{{ connector.name }}</strong>
                      <span
                        class="badge"
                        :data-status="connector.status === 'available' ? 'success' : 'neutral'"
                      >
                        {{ connector.status === 'available' ? $t('integrations.available') : $t('integrations.planned') }}
                      </span>
                    </header>

                    <p class="text-light flex-1">{{ connector.description }}</p>

                    <div class="hstack gap-1 flex-wrap">
                      <span
                        v-for="cap in connector.capabilities"
                        :key="cap"
                        class="badge"
                        data-label
                      >
                        {{ cap }}
                      </span>
                    </div>

                    <div class="hstack justify-end">
                      <button
                        type="button"
                        class="small"
                        :disabled="connector.status !== 'available'"
                        @click="openConnectModal(connector)"
                      >
                        <Plus :size="14" />
                        {{ $t('integrations.connect') }}
                      </button>
                    </div>
                  </article>
                </div>
              </div>
            </article>
          </div>

          <!-- 3. Module Access -->
          <div role="tabpanel">
            <article class="card vstack gap-4">
              <header>
                <h3>{{ $t('integrations.moduleAccessTitle') }}</h3>
                <small class="text-light">{{ $t('integrations.moduleAccessSubtitle') }}</small>
              </header>

              <div v-if="connections.length === 0" data-empty>
                <strong>{{ $t('integrations.emptyTitle') }}</strong>
                <span>{{ $t('integrations.emptyDesc') }}</span>
              </div>

              <div v-else class="vstack gap-3">
                <article v-for="conn in connections" :key="conn.id" class="card vstack gap-3">
                  <header class="hstack justify-between">
                    <div class="hstack gap-2">
                      <strong>{{ conn.display_name }}</strong>
                      <span class="badge" data-label>{{ conn.connector_key }}</span>
                    </div>
                    <button type="button" class="outline small" @click="openAccessModal(conn)">
                      <Settings :size="14" />
                      {{ $t('common.edit') }}
                    </button>
                  </header>
                  <div class="row">
                    <div v-for="mod in WHATS_MATE_MODULES" :key="mod.key" class="col-4">
                      <div class="vstack gap-1">
                        <strong>{{ mod.label }}</strong>
                        <div class="hstack gap-1 flex-wrap">
                          <span
                            v-for="cap in (conn.module_access?.[mod.key] ?? [])"
                            :key="cap"
                            class="badge"
                            data-status="success"
                          >
                            {{ cap }}
                          </span>
                          <small v-if="!(conn.module_access?.[mod.key]?.length)" class="text-light">
                            {{ $t('integrations.noAccess') }}
                          </small>
                        </div>
                      </div>
                    </div>
                  </div>
                </article>
              </div>
            </article>
          </div>

          <!-- 4. Synced Data & Activity -->
          <div role="tabpanel">
            <div class="vstack gap-6">
              <article class="card vstack gap-4">
                <header>
                  <h3>{{ $t('integrations.syncedProductsTitle') }}</h3>
                  <small class="text-light">{{ $t('integrations.syncedProductsSubtitle') }}</small>
                </header>
                <DataTable
                  :items="products"
                  :columns="productColumns"
                  :empty-icon="Layers"
                  :empty-title="$t('integrations.noProductsTitle')"
                  :empty-description="$t('integrations.noProductsDesc')"
                  :page-size="10"
                  item-name="products"
                >
                  <template #cell-sku="{ item }"><code>{{ item.sku }}</code></template>
                  <template #cell-price="{ item }">{{ item.price }} {{ item.currency }}</template>
                  <template #cell-inventory_qty="{ item }">
                    <span class="badge" :data-status="item.inventory_qty > 0 ? 'success' : 'danger'">
                      {{ item.inventory_qty }}
                    </span>
                  </template>
                </DataTable>
              </article>

              <article class="card vstack gap-4">
                <header>
                  <h3>{{ $t('integrations.syncedOrdersTitle') }}</h3>
                </header>
                <DataTable
                  :items="orders"
                  :columns="orderColumns"
                  :empty-icon="Store"
                  :empty-title="$t('integrations.noOrdersTitle')"
                  :empty-description="$t('integrations.noOrdersDesc')"
                  :page-size="10"
                  item-name="orders"
                >
                  <template #cell-order_number="{ item }"><code>#{{ item.order_number }}</code></template>
                  <template #cell-total_price="{ item }">{{ item.total_price }} {{ item.currency }}</template>
                </DataTable>
              </article>

              <article v-if="connections.length > 0" class="card vstack gap-4">
                <header class="hstack justify-between flex-wrap gap-2">
                  <h3>{{ $t('integrations.syncJobsTitle') }}</h3>
                  <select
                    v-model="selectedJobConnId"
                    class="w-auto"
                    @change="loadSyncJobs(selectedJobConnId)"
                  >
                    <option v-for="c in connections" :key="c.id" :value="c.id">
                      {{ c.display_name }}
                    </option>
                  </select>
                </header>
                <div v-if="syncJobs.length === 0" data-empty>
                  <strong>{{ $t('integrations.noJobsTitle') }}</strong>
                  <span>{{ $t('integrations.noJobsDesc') }}</span>
                </div>
                <div v-else class="scroll-x">
                  <table data-stack>
                    <thead>
                      <tr>
                        <th>{{ $t('common.status') }}</th>
                        <th>{{ $t('integrations.itemsSynced') }}</th>
                        <th>{{ $t('integrations.startedAt') }}</th>
                        <th>{{ $t('common.error') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="job in syncJobs" :key="job.id">
                        <td>
                          <span class="badge" :data-status="job.status === 'completed' ? 'success' : 'danger'">
                            {{ job.status }}
                          </span>
                        </td>
                        <td>{{ job.items_synced }}</td>
                        <td>{{ formatTime(job.started_at) }}</td>
                        <td><small class="text-light">{{ job.error_message || '-' }}</small></td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </article>
            </div>
          </div>
        </ot-tabs>
      </div>
    </div>

    <!-- Connect Third-Party Modal -->
    <Modal
      v-model:open="connectModalOpen"
      :title="activeConnector ? $t('integrations.connectTitle', { name: activeConnector.name }) : ''"
      :description="activeConnector?.description"
    >
      <form v-if="activeConnector" class="vstack gap-3" @submit.prevent="submitConnect">
        <label data-field>
          {{ $t('integrations.displayName') }}
          <input v-model="connectForm.display_name" type="text" required />
        </label>

        <template v-for="field in activeConnector.fields" :key="field.key">
          <label v-if="field.key === 'base_url'" data-field>
            {{ field.label }}
            <input
              v-model="connectForm.base_url"
              type="url"
              :placeholder="field.placeholder"
              :required="field.required"
            />
          </label>
          <label v-else-if="field.key === 'api_version'" data-field>
            {{ field.label }}
            <input
              v-model="connectForm.api_version"
              type="text"
              :placeholder="field.placeholder"
            />
          </label>
          <label v-else data-field>
            {{ field.label }}
            <input
              v-model="connectForm.credentials[field.key]"
              :type="field.type === 'password' ? 'password' : 'text'"
              autocomplete="off"
              :placeholder="field.placeholder"
              :required="field.required"
            />
          </label>
        </template>

        <div class="vstack gap-2">
          <strong data-field-label>{{ $t('integrations.allowedCapabilities') }}</strong>
          <div class="hstack gap-2 flex-wrap">
            <label v-for="cap in activeConnector.capabilities" :key="cap" class="hstack gap-1">
              <input
                type="checkbox"
                :checked="connectForm.capabilities.includes(cap)"
                @change="toggleConnectCapability(cap)"
              />
              <span>{{ cap }}</span>
            </label>
          </div>
        </div>

        <label data-field>
          <span class="hstack justify-between">
            <span>{{ $t('integrations.testImmediately') }}</span>
            <input v-model="connectForm.testOnSave" type="checkbox" role="switch" />
          </span>
        </label>
      </form>

      <template #footer>
        <button type="button" class="outline" @click="connectModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isSubmittingConnect"
          :aria-busy="isSubmittingConnect"
          @click="submitConnect"
        >
          {{ $t('integrations.saveConnection') }}
        </button>
      </template>
    </Modal>

    <!-- Edit Module Access Modal -->
    <Modal
      v-model:open="accessModalOpen"
      :title="editingConnection ? $t('integrations.moduleAccessModalTitle', { name: editingConnection.display_name }) : ''"
      size="large"
    >
      <div v-if="editingConnection" class="vstack gap-4">
        <article v-for="mod in WHATS_MATE_MODULES" :key="mod.key" class="card vstack gap-2">
          <strong>{{ mod.label }}</strong>
          <div class="hstack gap-3 flex-wrap">
            <label v-for="cap in editingConnection.capabilities" :key="cap" class="hstack gap-1">
              <input
                type="checkbox"
                :checked="(editingModuleAccess[mod.key] ?? []).includes(cap)"
                @change="toggleModuleCap(mod.key, cap)"
              />
              <span>{{ cap }}</span>
            </label>
          </div>
        </article>
      </div>

      <template #footer>
        <button type="button" class="outline" @click="accessModalOpen = false">
          {{ $t('common.cancel') }}
        </button>
        <button
          type="button"
          :disabled="isSavingAccess"
          :aria-busy="isSavingAccess"
          @click="saveModuleAccess"
        >
          {{ $t('common.save') }}
        </button>
      </template>
    </Modal>

    <!-- Confirm Disconnect -->
    <ConfirmDialog
      v-model:open="deleteDialogOpen"
      :title="$t('integrations.disconnectTitle')"
      :description="$t('integrations.disconnectDesc', { name: connectionToDelete?.display_name ?? '' })"
      :confirm-label="$t('integrations.disconnect')"
      variant="destructive"
      :is-submitting="isDeleting"
      @confirm="disconnectConfirmed"
    />
  </div>
</template>
