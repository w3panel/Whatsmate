<script setup lang="ts">
import { ref, computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { Send, RotateCcw, Bot, UserX, Sparkles, Play } from '@/lib/icons'
import {
  SAMPLE_PRODUCTS,
  SAMPLE_ORDERS,
  simulateSalesAgentTurn,
  type SampleProduct,
  type SampleOrder,
  type SalesAgentProfile,
  type PlaygroundMessage,
  type OwnershipState,
  type SalesOrderApproval,
  type SalesLeadRecord,
  type SalesToolExecutionLog,
} from './salesAgentData'

const props = defineProps<{
  agent: SalesAgentProfile
  liveProducts?: SampleProduct[]
  liveOrders?: SampleOrder[]
}>()

const activeProducts = computed(() =>
  props.liveProducts && props.liveProducts.length > 0 ? props.liveProducts : SAMPLE_PRODUCTS,
)
const activeOrders = computed(() =>
  props.liveOrders && props.liveOrders.length > 0 ? props.liveOrders : SAMPLE_ORDERS,
)
const isUsingLiveData = computed(
  () => Boolean((props.liveProducts && props.liveProducts.length > 0) || (props.liveOrders && props.liveOrders.length > 0)),
)

const emit = defineEmits<{
  'approval-created': [approval: SalesOrderApproval]
  'lead-captured': [lead: SalesLeadRecord]
  'logs-recorded': [logs: SalesToolExecutionLog[]]
}>()

const { t } = useI18n()

const ownership = ref<OwnershipState>('ai_sales_agent')
const draftPrompt = ref('')
const chatScrollEl = ref<HTMLElement | null>(null)

function timeNow(): string {
  return new Date().toTimeString().slice(0, 5)
}

function createInitialMessages(): PlaygroundMessage[] {
  return [
    {
      id: 'msg-welcome',
      sender: 'agent',
      text: `Hi! I'm ${props.agent.name}. Ask about product stock, order #WM-1042, recommendations, or place a test order draft.`,
      timestamp: timeNow(),
    },
  ]
}

const messages = ref<PlaygroundMessage[]>(createInitialMessages())

const quickPrompts = [
  'Do you have Wireless Earbuds Pro in stock?',
  'Where is my order #WM-1042?',
  'Recommend audio gear under $100',
  'Order 2x Smart Watch Sport',
  'I want to speak with a human agent',
]

function resetConversation() {
  ownership.value = 'ai_sales_agent'
  draftPrompt.value = ''
  messages.value = createInitialMessages()
}

function resumeAI() {
  ownership.value = 'ai_sales_agent'
  messages.value.push({
    id: `sys-${Date.now()}`,
    sender: 'system',
    text: t('salesAgent.playground.aiResumed'),
    timestamp: timeNow(),
  })
}

async function sendMessage(overrideText?: string) {
  const content = (overrideText ?? draftPrompt.value).trim()
  if (!content) return

  if (!overrideText) {
    draftPrompt.value = ''
  }

  messages.value.push({
    id: `cust-${Date.now()}`,
    sender: 'customer',
    text: content,
    timestamp: timeNow(),
  })

  const outcome = simulateSalesAgentTurn(content, props.agent, ownership.value, {
    products: activeProducts.value,
    orders: activeOrders.value,
  })

  if (outcome.handoverTriggered) {
    ownership.value = 'human_handover'
  }

  messages.value.push({
    id: `agent-${Date.now() + 1}`,
    sender: 'agent',
    text: outcome.replyText,
    timestamp: timeNow(),
    toolCalls: outcome.toolCalls,
  })

  if (outcome.newApproval) {
    emit('approval-created', outcome.newApproval)
  }
  if (outcome.newLead) {
    emit('lead-captured', outcome.newLead)
  }
  if (outcome.toolCalls.length > 0) {
    const newLogs: SalesToolExecutionLog[] = outcome.toolCalls.map((call, idx) => ({
      id: `LOG-${Date.now()}-${idx}`,
      timestamp: new Date().toTimeString().slice(0, 8),
      agentName: props.agent.name,
      contact: 'Playground Visitor',
      toolKey: call.tool,
      connector: call.connector,
      status: call.status,
      durationMs: 75 + idx * 45,
      summary: call.summary,
    }))
    emit('logs-recorded', newLogs)
  }

  await nextTick()
  if (chatScrollEl.value) {
    chatScrollEl.value.scrollTop = chatScrollEl.value.scrollHeight
  }
}

function toolStatusTone(status: 'success' | 'approval_queued' | 'blocked'): 'success' | 'warning' | 'danger' {
  if (status === 'success') return 'success'
  if (status === 'approval_queued') return 'warning'
  return 'danger'
}
</script>

<template>
  <div class="row">
    <!-- Simulated WhatsApp Conversation -->
    <article class="card vstack gap-3 col-7">
      <header class="hstack justify-between flex-wrap gap-2">
        <div class="hstack gap-2">
          <Bot :size="16" />
          <h3>{{ $t('salesAgent.playground.title') }}</h3>
          <span
            class="badge"
            :data-status="ownership === 'ai_sales_agent' ? 'success' : 'warning'"
          >
            {{
              ownership === 'ai_sales_agent'
                ? $t('salesAgent.playground.ownerAi')
                : $t('salesAgent.playground.ownerHuman')
            }}
          </span>
        </div>
        <div class="hstack gap-2">
          <button
            v-if="ownership === 'human_handover'"
            type="button"
            class="small outline"
            @click="resumeAI"
          >
            <Play :size="14" />
            {{ $t('salesAgent.playground.resumeAi') }}
          </button>
          <button type="button" class="small outline" @click="resetConversation">
            <RotateCcw :size="14" />
            {{ $t('salesAgent.playground.reset') }}
          </button>
        </div>
      </header>

      <!-- Quick sample prompts -->
      <div class="hstack gap-2 flex-wrap">
        <button
          v-for="sample in quickPrompts"
          :key="sample"
          type="button"
          class="outline small"
          @click="sendMessage(sample)"
        >
          <Sparkles :size="12" />
          {{ sample }}
        </button>
      </div>

      <!-- Chat thread -->
      <div
        ref="chatScrollEl"
        data-chat-canvas
        class="vstack gap-3 scroll-y h-builder"
      >
        <template v-for="msg in messages" :key="msg.id">
          <div v-if="msg.sender === 'system'" class="hstack justify-center">
            <span class="badge" data-date-pill>{{ msg.text }}</span>
          </div>

          <div
            v-else-if="msg.sender === 'customer'"
            class="flex justify-end"
          >
            <article class="card" data-bubble="outgoing">
              <p>{{ msg.text }}</p>
              <div data-bubble-time class="hstack justify-between gap-3">
                <small class="text-light">{{ $t('salesAgent.playground.customerLabel') }}</small>
                <small class="text-light">{{ msg.timestamp }}</small>
              </div>
            </article>
          </div>

          <div
            v-else
            class="vstack gap-1"
          >
            <div class="flex">
              <article class="card" data-bubble="incoming">
                <p>{{ msg.text }}</p>
                <div data-bubble-time class="hstack justify-between gap-3">
                  <small class="text-light">{{ agent.name }}</small>
                  <small class="text-light">{{ msg.timestamp }}</small>
                </div>
              </article>
            </div>

            <!-- Tool calls trace under agent reply -->
            <div v-if="msg.toolCalls && msg.toolCalls.length > 0" class="hstack gap-2 flex-wrap">
              <span
                v-for="(call, idx) in msg.toolCalls"
                :key="idx"
                class="badge"
                :data-status="toolStatusTone(call.status)"
                :title="call.summary"
              >
                {{ call.tool }} ({{ call.connector }})
              </span>
            </div>
          </div>
        </template>
      </div>

      <!-- Composer -->
      <form class="hstack gap-2" @submit.prevent="sendMessage()">
        <input
          v-model="draftPrompt"
          type="text"
          :placeholder="$t('salesAgent.playground.inputPlaceholder')"
          :aria-label="$t('salesAgent.playground.inputPlaceholder')"
        />
        <button type="submit" :disabled="!draftPrompt.trim()">
          <Send :size="16" />
          {{ $t('salesAgent.playground.send') }}
        </button>
      </form>
    </article>

    <!-- Sample Integration Context Inspector -->
    <article class="card vstack gap-4 col-5">
      <header class="hstack justify-between">
        <h3>{{ $t('salesAgent.playground.sampleContextTitle') }}</h3>
        <span class="badge" :data-status="isUsingLiveData ? 'success' : undefined" :data-label="!isUsingLiveData ? true : undefined">
          {{ isUsingLiveData ? $t('salesAgent.liveBadge') : $t('salesAgent.sampleBadge') }}
        </span>
      </header>
      <p class="text-light">
        {{ $t('salesAgent.playground.sampleContextDesc') }}
      </p>

      <div class="vstack gap-2">
        <strong>{{ $t('salesAgent.playground.sampleCatalog') }}</strong>
        <div class="scroll-x">
          <table>
            <thead>
              <tr>
                <th>SKU</th>
                <th>{{ $t('common.name') }}</th>
                <th>{{ $t('salesAgent.playground.price') }}</th>
                <th>{{ $t('salesAgent.playground.stock') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="prod in activeProducts" :key="prod.id">
                <td><code>{{ prod.sku }}</code></td>
                <td>{{ prod.name }}</td>
                <td>${{ prod.price }}</td>
                <td>
                  <span class="badge" :data-status="prod.stock > 0 ? 'success' : 'danger'">
                    {{ prod.stock }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="vstack gap-2">
        <strong>{{ $t('salesAgent.playground.sampleOrders') }}</strong>
        <div class="vstack gap-2">
          <article
            v-for="ord in activeOrders"
            :key="ord.id"
            class="card hstack justify-between gap-2"
          >
            <div class="vstack">
              <strong>#{{ ord.id }} · {{ ord.customerName }}</strong>
              <small class="text-light">{{ ord.itemsSummary }} · {{ ord.trackingCode }}</small>
            </div>
            <span class="badge" :data-status="ord.status === 'Delivered' ? 'success' : 'info'">
              {{ ord.status }}
            </span>
          </article>
        </div>
      </div>

      <div role="alert" class="hstack gap-2">
        <UserX :size="16" />
        <small>{{ $t('salesAgent.playground.routingNote') }}</small>
      </div>
    </article>
  </div>
</template>
