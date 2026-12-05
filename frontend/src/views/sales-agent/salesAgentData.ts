export type BusinessCategory = 'ecommerce' | 'retail' | 'b2b' | 'services' | 'custom'
export type AgentStatus = 'active' | 'paused'
export type AIConfigMode = 'inherit' | 'custom'
export type ToolPolicy = 'enabled' | 'approval_required' | 'disabled'
export type ApprovalStatus = 'pending' | 'approved' | 'rejected'
export type LeadStage = 'new' | 'qualified' | 'proposal' | 'handed_over'
export type OwnershipState = 'ai_sales_agent' | 'human_handover'

export type SalesToolKey =
  | 'search_products'
  | 'get_product_details'
  | 'get_inventory'
  | 'get_order_status'
  | 'capture_lead'
  | 'qualify_lead'
  | 'recommend_products'
  | 'prepare_order'
  | 'request_order_approval'
  | 'request_human_handover'

export interface SalesAgentToolConfig {
  key: SalesToolKey
  label: string
  category: 'catalog' | 'inventory' | 'orders' | 'leads' | 'handover'
  connector: string
  description: string
  policy: ToolPolicy
  supportsApprovalGate?: boolean
}

export interface SalesAgentProfile {
  id: string
  name: string
  description: string
  businessType: BusinessCategory
  channelId: string
  channelName: string
  status: AgentStatus
  aiMode: AIConfigMode
  customProvider: string
  customModel: string
  hasCustomApiKey: boolean
  tone: 'friendly' | 'consultative' | 'concise' | 'formal'
  instructions: string
  workingHoursOnly: boolean
  handoverOnLowConfidence: boolean
  handoverKeyword: string
  orderApprovalRequired: boolean
  tools: Record<SalesToolKey, ToolPolicy>
  conversationsHandled: number
}

export interface SampleProduct {
  id: string
  sku: string
  name: string
  category: string
  price: number
  currency: string
  stock: number
  source: string
  syncedAt: string
}

export interface SampleOrder {
  id: string
  customerName: string
  itemsSummary: string
  total: number
  currency: string
  status: string
  trackingCode: string
  source: string
  updatedAt: string
}

export interface SalesOrderApproval {
  id: string
  agentId: string
  agentName: string
  customerName: string
  customerPhone: string
  itemsSummary: string
  quantity: number
  unitPrice: number
  total: number
  currency: string
  stockVerified: boolean
  availableStock: number
  status: ApprovalStatus
  source: string
  createdAt: string
  reviewedBy?: string
  reviewedAt?: string
}

export interface SalesLeadRecord {
  id: string
  agentId: string
  contactName: string
  phone: string
  interest: string
  budget: string
  stage: LeadStage
  sourceConversation: string
  createdAt: string
}

export interface SalesToolExecutionLog {
  id: string
  timestamp: string
  agentName: string
  contact: string
  toolKey: SalesToolKey
  connector: string
  status: 'success' | 'approval_queued' | 'blocked'
  durationMs: number
  summary: string
}

export interface PlaygroundMessage {
  id: string
  sender: 'customer' | 'agent' | 'system'
  text: string
  timestamp: string
  toolCalls?: Array<{
    tool: SalesToolKey
    connector: string
    status: 'success' | 'approval_queued' | 'blocked'
    summary: string
  }>
}

export interface ToolCatalogDefinition {
  key: SalesToolKey
  label: string
  category: SalesAgentToolConfig['category']
  connector: string
  description: string
  supportsApprovalGate?: boolean
}

export const INITIAL_TOOL_CATALOG: ToolCatalogDefinition[] = [
  {
    key: 'search_products',
    label: 'Search products',
    category: 'catalog',
    connector: 'Shopify (Sample)',
    description: 'Search normalized product catalog by name, SKU, category, or price ceiling.',
  },
  {
    key: 'get_product_details',
    label: 'Get product details',
    category: 'catalog',
    connector: 'Shopify (Sample)',
    description: 'Fetch verified price, variants, and product specifications.',
  },
  {
    key: 'get_inventory',
    label: 'Live inventory check',
    category: 'inventory',
    connector: 'Odoo ERP (Sample)',
    description: 'Read live warehouse stock levels before quoting availability.',
  },
  {
    key: 'get_order_status',
    label: 'Order status lookup',
    category: 'orders',
    connector: 'Shopify (Sample)',
    description: 'Retrieve customer order fulfilment state and tracking code.',
  },
  {
    key: 'recommend_products',
    label: 'Product recommendations',
    category: 'catalog',
    connector: 'Shopify (Sample)',
    description: 'Suggest matching in-stock items based on customer budget and intent.',
  },
  {
    key: 'capture_lead',
    label: 'Capture lead',
    category: 'leads',
    connector: 'HubSpot CRM (Sample)',
    description: 'Create a tenant-scoped lead linked to the WhatsApp conversation.',
  },
  {
    key: 'qualify_lead',
    label: 'Qualify lead',
    category: 'leads',
    connector: 'HubSpot CRM (Sample)',
    description: 'Score purchase intent, budget, and timeline on captured leads.',
  },
  {
    key: 'prepare_order',
    label: 'Prepare order draft',
    category: 'orders',
    connector: 'Shopify (Sample)',
    description: 'Validate product, quantity, and price into a draft — never finalizes directly.',
    supportsApprovalGate: true,
  },
  {
    key: 'request_order_approval',
    label: 'Request order approval',
    category: 'orders',
    connector: 'WhatsMate Approvals',
    description: 'Submit an idempotent order draft to authorized humans for review.',
    supportsApprovalGate: true,
  },
  {
    key: 'request_human_handover',
    label: 'Human handover',
    category: 'handover',
    connector: 'WhatsMate Routing',
    description: 'Pause AI replies and transfer ownership to a human sales agent.',
  },
]

export const DEFAULT_TOOL_POLICIES: Record<SalesToolKey, ToolPolicy> = {
  search_products: 'enabled',
  get_product_details: 'enabled',
  get_inventory: 'enabled',
  get_order_status: 'enabled',
  recommend_products: 'enabled',
  capture_lead: 'enabled',
  qualify_lead: 'enabled',
  prepare_order: 'approval_required',
  request_order_approval: 'enabled',
  request_human_handover: 'enabled',
}

export const SAMPLE_PRODUCTS: SampleProduct[] = [
  {
    id: 'prod-1',
    sku: 'WM-EAR-201',
    name: 'Wireless Earbuds Pro',
    category: 'Audio',
    price: 79,
    currency: 'USD',
    stock: 18,
    source: 'Shopify + Odoo (Sample)',
    syncedAt: '2 mins ago',
  },
  {
    id: 'prod-2',
    sku: 'WM-WAT-305',
    name: 'Smart Watch Sport',
    category: 'Wearables',
    price: 149,
    currency: 'USD',
    stock: 7,
    source: 'Shopify + Odoo (Sample)',
    syncedAt: '2 mins ago',
  },
  {
    id: 'prod-3',
    sku: 'WM-SPK-110',
    name: 'Compact Travel Speaker',
    category: 'Audio',
    price: 59,
    currency: 'USD',
    stock: 24,
    source: 'Shopify + Odoo (Sample)',
    syncedAt: '5 mins ago',
  },
  {
    id: 'prod-4',
    sku: 'WM-HUB-400',
    name: 'USB-C Desk Dock',
    category: 'Accessories',
    price: 89,
    currency: 'USD',
    stock: 0,
    source: 'Shopify + Odoo (Sample)',
    syncedAt: '5 mins ago',
  },
]

export const SAMPLE_ORDERS: SampleOrder[] = [
  {
    id: 'WM-1042',
    customerName: 'Aarav Menon',
    itemsSummary: '1x Wireless Earbuds Pro',
    total: 79,
    currency: 'USD',
    status: 'In transit',
    trackingCode: 'TRK-88412-IN',
    source: 'Shopify (Sample)',
    updatedAt: 'Today, 09:40',
  },
  {
    id: 'WM-1038',
    customerName: 'Elena Costa',
    itemsSummary: '1x Smart Watch Sport',
    total: 149,
    currency: 'USD',
    status: 'Delivered',
    trackingCode: 'TRK-88109-EU',
    source: 'Shopify (Sample)',
    updatedAt: 'Yesterday, 16:15',
  },
]

export function createInitialAgents(): SalesAgentProfile[] {
  return [
    {
      id: 'smart-sales-assistant',
      name: 'Smart Sales Assistant',
      description: 'Default e-commerce virtual sales agent for product Q&A, live stock checks, order status, lead capture, and approval-gated order drafts.',
      businessType: 'ecommerce',
      channelId: 'sample-main-business',
      channelName: 'Main Business Number',
      status: 'active',
      aiMode: 'inherit',
      customProvider: 'openai',
      customModel: 'gpt-4o-mini',
      hasCustomApiKey: false,
      tone: 'consultative',
      instructions:
        'Help customers discover products, verify stock and order status strictly from Integration Hub tool outputs, capture qualified leads, and submit order drafts for human approval. Never invent inventory or confirm unapproved orders.',
      workingHoursOnly: false,
      handoverOnLowConfidence: true,
      handoverKeyword: 'human, agent, representative',
      orderApprovalRequired: true,
      tools: { ...DEFAULT_TOOL_POLICIES },
      conversationsHandled: 42,
    },
    {
      id: 'order-assistant',
      name: 'Order Assistant',
      description: 'Focused on post-purchase order tracking, fulfilment updates, and escalation to human support when delivery issues arise.',
      businessType: 'ecommerce',
      channelId: 'sample-main-business',
      channelName: 'Main Business Number',
      status: 'paused',
      aiMode: 'inherit',
      customProvider: 'anthropic',
      customModel: 'claude-3-5-sonnet-latest',
      hasCustomApiKey: false,
      tone: 'concise',
      instructions:
        'Look up verified order statuses and tracking codes. Escalate damaged, delayed, or refund requests to human agents immediately.',
      workingHoursOnly: true,
      handoverOnLowConfidence: true,
      handoverKeyword: 'refund, complaint, human',
      orderApprovalRequired: true,
      tools: {
        ...DEFAULT_TOOL_POLICIES,
        capture_lead: 'disabled',
        qualify_lead: 'disabled',
        prepare_order: 'disabled',
        request_order_approval: 'disabled',
      },
      conversationsHandled: 15,
    },
  ]
}

export function createInitialApprovals(): SalesOrderApproval[] {
  return [
    {
      id: 'APR-2041',
      agentId: 'smart-sales-assistant',
      agentName: 'Smart Sales Assistant',
      customerName: 'Nadia Patel',
      customerPhone: '+91 98201 44120',
      itemsSummary: '1x Wireless Earbuds Pro',
      quantity: 1,
      unitPrice: 79,
      total: 79,
      currency: 'USD',
      stockVerified: true,
      availableStock: 18,
      status: 'pending',
      source: 'Shopify + Odoo (Sample)',
      createdAt: '12 mins ago',
    },
    {
      id: 'APR-2039',
      agentId: 'smart-sales-assistant',
      agentName: 'Smart Sales Assistant',
      customerName: 'Liam Brooks',
      customerPhone: '+1 415 555 0148',
      itemsSummary: '2x Compact Travel Speaker',
      quantity: 2,
      unitPrice: 59,
      total: 118,
      currency: 'USD',
      stockVerified: true,
      availableStock: 24,
      status: 'approved',
      source: 'Shopify + Odoo (Sample)',
      createdAt: '2 hours ago',
      reviewedBy: 'Sales Manager (Sample)',
      reviewedAt: '1 hour ago',
    },
  ]
}

export function createInitialLeads(): SalesLeadRecord[] {
  return [
    {
      id: 'LEAD-901',
      agentId: 'smart-sales-assistant',
      contactName: 'Nadia Patel',
      phone: '+91 98201 44120',
      interest: 'Wireless Earbuds Pro (bulk inquiry)',
      budget: '$80 - $250',
      stage: 'qualified',
      sourceConversation: 'WhatsApp • Main Business Number',
      createdAt: '14 mins ago',
    },
    {
      id: 'LEAD-898',
      agentId: 'smart-sales-assistant',
      contactName: 'Rohan Kulkarni',
      phone: '+91 97654 22019',
      interest: 'Smart Watch Sport',
      budget: '$150',
      stage: 'proposal',
      sourceConversation: 'WhatsApp • Main Business Number',
      createdAt: '1 hour ago',
    },
    {
      id: 'LEAD-894',
      agentId: 'smart-sales-assistant',
      contactName: 'Maya Lin',
      phone: '+65 9123 4567',
      interest: 'USB-C Desk Dock restock alert',
      budget: '$90',
      stage: 'new',
      sourceConversation: 'WhatsApp • Main Business Number',
      createdAt: 'Yesterday',
    },
  ]
}

export function createInitialLogs(): SalesToolExecutionLog[] {
  return [
    {
      id: 'LOG-501',
      timestamp: '11:18:04',
      agentName: 'Smart Sales Assistant',
      contact: 'Nadia Patel',
      toolKey: 'get_inventory',
      connector: 'Odoo ERP (Sample)',
      status: 'success',
      durationMs: 142,
      summary: 'Checked WM-EAR-201 stock: 18 units available.',
    },
    {
      id: 'LOG-502',
      timestamp: '11:18:22',
      agentName: 'Smart Sales Assistant',
      contact: 'Nadia Patel',
      toolKey: 'request_order_approval',
      connector: 'WhatsMate Approvals',
      status: 'approval_queued',
      durationMs: 68,
      summary: 'Created draft APR-2041 (1x Wireless Earbuds Pro, $79) awaiting human approval.',
    },
    {
      id: 'LOG-503',
      timestamp: '10:42:11',
      agentName: 'Smart Sales Assistant',
      contact: 'Aarav Menon',
      toolKey: 'get_order_status',
      connector: 'Shopify (Sample)',
      status: 'success',
      durationMs: 185,
      summary: 'Order WM-1042 status: In transit (TRK-88412-IN).',
    },
  ]
}

export interface SimulationOutcome {
  replyText: string
  toolCalls: NonNullable<PlaygroundMessage['toolCalls']>
  newApproval?: SalesOrderApproval
  newLead?: SalesLeadRecord
  handoverTriggered?: boolean
}

function nowTimeLabel(): string {
  const now = new Date()
  return now.toTimeString().slice(0, 8)
}

/**
 * Deterministic prototype simulator for the Test Playground.
 * Enforces the active agent's tool permissions and approval gates so admins
 * can test how disabling tools or enabling approval affects replies.
 */
export function simulateSalesAgentTurn(
  prompt: string,
  agent: SalesAgentProfile,
  ownership: OwnershipState,
  context?: { products?: SampleProduct[]; orders?: SampleOrder[] },
): SimulationOutcome {
  const products = context?.products?.length ? context.products : SAMPLE_PRODUCTS
  const orders = context?.orders?.length ? context.orders : SAMPLE_ORDERS
  const text = prompt.trim()
  const lower = text.toLowerCase()

  if (ownership === 'human_handover') {
    return {
      replyText: 'AI replies are currently paused because a human agent owns this conversation. Resume AI control to continue automated testing.',
      toolCalls: [],
    }
  }

  if (agent.status === 'paused') {
    return {
      replyText: `${agent.name} is currently paused. Activate the agent in the header or Configuration tab to test automated responses.`,
      toolCalls: [],
    }
  }

  // 1. Human handover check
  if (lower.includes('human') || lower.includes('person') || lower.includes('support') || lower.includes('agent')) {
    if (agent.tools.request_human_handover === 'disabled') {
      return {
        replyText: 'Human handover tool is currently disabled for this agent. Enable `request_human_handover` in Capabilities & Tools to allow transfers.',
        toolCalls: [
          {
            tool: 'request_human_handover',
            connector: 'WhatsMate Routing',
            status: 'blocked',
            summary: 'Blocked by agent capability policy (disabled).',
          },
        ],
      }
    }
    return {
      replyText: 'I am transferring you to a human sales specialist now and pausing automated replies so our team can assist you directly.',
      handoverTriggered: true,
      toolCalls: [
        {
          tool: 'request_human_handover',
          connector: 'WhatsMate Routing',
          status: 'success',
          summary: 'Ownership transferred to human queue; AI replies paused.',
        },
      ],
    }
  }

  // 2. Order creation / purchase intent
  if (lower.includes('buy') || lower.includes('order 2x') || lower.includes('place order') || lower.includes('create order')) {
    const product =
      products.find(p => lower.includes(p.name.toLowerCase())) ??
      (lower.includes('earbuds') ? products[0] : products[1] ?? products[0])
    const qtyMatch = lower.match(/\b(\d+)\s*x?\b/)
    const qty = qtyMatch ? Math.max(1, Math.min(10, Number(qtyMatch[1]))) : 1
    const toolCalls: NonNullable<PlaygroundMessage['toolCalls']> = []

    if (agent.tools.get_inventory === 'disabled') {
      return {
        replyText: 'I cannot verify live stock right now because `get_inventory` is disabled for this agent, so I cannot prepare an order draft.',
        toolCalls: [
          {
            tool: 'get_inventory',
            connector: 'Odoo ERP (Sample)',
            status: 'blocked',
            summary: 'Blocked: get_inventory capability is disabled.',
          },
        ],
      }
    }

    toolCalls.push({
      tool: 'get_inventory',
      connector: 'Odoo ERP (Sample)',
      status: 'success',
      summary: `Verified ${product.sku} stock: ${product.stock} available.`,
    })

    if (agent.tools.prepare_order === 'disabled') {
      return {
        replyText: `${product.name} is in stock (${product.stock} units at $${product.price} each), but order drafting is disabled for this agent. Would you like me to connect you with a human sales agent?`,
        toolCalls: [
          ...toolCalls,
          {
            tool: 'prepare_order',
            connector: 'Shopify (Sample)',
            status: 'blocked',
            summary: 'Blocked: prepare_order capability is disabled.',
          },
        ],
      }
    }

    const total = qty * product.price
    const approvalId = `APR-${Math.floor(2050 + Math.random() * 800)}`
    const requiresApproval = agent.orderApprovalRequired || agent.tools.prepare_order === 'approval_required'

    toolCalls.push({
      tool: 'prepare_order',
      connector: 'Shopify (Sample)',
      status: requiresApproval ? 'approval_queued' : 'success',
      summary: `Prepared draft for ${qty}x ${product.name} ($${total}).`,
    })

    if (requiresApproval) {
      toolCalls.push({
        tool: 'request_order_approval',
        connector: 'WhatsMate Approvals',
        status: 'approval_queued',
        summary: `Queued ${approvalId} for human manager review.`,
      })
    }

    const newApproval: SalesOrderApproval = {
      id: approvalId,
      agentId: agent.id,
      agentName: agent.name,
      customerName: 'Priya Sharma (Test)',
      customerPhone: '+91 98111 00421',
      itemsSummary: `${qty}x ${product.name}`,
      quantity: qty,
      unitPrice: product.price,
      total,
      currency: product.currency,
      stockVerified: product.stock >= qty,
      availableStock: product.stock,
      status: 'pending',
      source: 'Shopify + Odoo (Sample)',
      createdAt: `Just now (${nowTimeLabel()})`,
    }

    const newLead: SalesLeadRecord | undefined =
      agent.tools.capture_lead !== 'disabled'
        ? {
            id: `LEAD-${Math.floor(910 + Math.random() * 80)}`,
            agentId: agent.id,
            contactName: 'Priya Sharma (Test)',
            phone: '+91 98111 00421',
            interest: `${qty}x ${product.name}`,
            budget: `$${total}`,
            stage: 'qualified',
            sourceConversation: `Playground • ${agent.channelName}`,
            createdAt: 'Just now',
          }
        : undefined

    if (newLead) {
      toolCalls.push({
        tool: 'capture_lead',
        connector: 'HubSpot CRM (Sample)',
        status: 'success',
        summary: `Captured lead ${newLead.id} for Priya Sharma.`,
      })
    }

    return {
      replyText: requiresApproval
        ? `I verified stock for ${qty}x ${product.name} (${product.stock} available at $${product.price} each, total $${total}) and created order draft ${approvalId}. A team member will review and approve it before final confirmation.`
        : `Order draft ${approvalId} prepared for ${qty}x ${product.name} ($${total}).`,
      toolCalls,
      newApproval,
      newLead,
    }
  }

  // 3. Order status check
  if (lower.includes('wm-1042') || lower.includes('order') || lower.includes('track') || lower.includes('status')) {
    if (agent.tools.get_order_status === 'disabled') {
      return {
        replyText: 'I cannot look up order status because `get_order_status` is disabled for this agent. Let me know if you want a human agent to check it.',
        toolCalls: [
          {
            tool: 'get_order_status',
            connector: 'Shopify (Sample)',
            status: 'blocked',
            summary: 'Blocked: get_order_status capability is disabled.',
          },
        ],
      }
    }
    const order =
      orders.find(o => lower.includes(o.id.toLowerCase())) ?? orders[0]
    return {
      replyText: `Order #${order.id} (${order.itemsSummary}) is currently "${order.status}" via tracking code ${order.trackingCode || 'pending'}. Source: ${order.source}.`,
      toolCalls: [
        {
          tool: 'get_order_status',
          connector: order.source,
          status: 'success',
          summary: `Fetched #${order.id}: ${order.status}.`,
        },
      ],
    }
  }

  // 4. Stock / inventory check
  if (lower.includes('stock') || lower.includes('available') || lower.includes('earbuds') || lower.includes('dock')) {
    const matched = products.find(p => lower.includes(p.name.toLowerCase()) || lower.includes(p.sku.toLowerCase()))
    const isDock = lower.includes('dock')
    const product = matched ?? (isDock && products[3] ? products[3] : products[0])
    if (agent.tools.get_inventory === 'disabled') {
      return {
        replyText: 'Live inventory checks are disabled on this agent, so I cannot confirm exact stock levels right now.',
        toolCalls: [
          {
            tool: 'get_inventory',
            connector: 'Odoo ERP (Sample)',
            status: 'blocked',
            summary: 'Blocked: get_inventory capability is disabled.',
          },
        ],
      }
    }
    const stockMsg =
      product.stock > 0
        ? `${product.name} (${product.sku}) is in stock with ${product.stock} units available at $${product.price} USD (checked via ${product.source}).`
        : `${product.name} (${product.sku}) is currently out of stock (0 units in ${product.source}). Would you like me to notify you or recommend an alternative?`
    return {
      replyText: stockMsg,
      toolCalls: [
        {
          tool: 'search_products',
          connector: 'Shopify (Sample)',
          status: 'success',
          summary: `Matched ${product.sku} (${product.name}).`,
        },
        {
          tool: 'get_inventory',
          connector: 'Odoo ERP (Sample)',
          status: 'success',
          summary: `Live stock check: ${product.stock} units.`,
        },
      ],
    }
  }

  // 5. Recommendations
  if (lower.includes('recommend') || lower.includes('under') || lower.includes('audio') || lower.includes('suggest')) {
    if (agent.tools.recommend_products === 'disabled') {
      return {
        replyText: 'Product recommendations are currently disabled for this agent.',
        toolCalls: [
          {
            tool: 'recommend_products',
            connector: 'Shopify (Sample)',
            status: 'blocked',
            summary: 'Blocked: recommend_products capability is disabled.',
          },
        ],
      }
    }
    const under100 = products.filter(p => p.price <= 100 && p.stock > 0)
    const list = under100.map(p => `${p.name} ($${p.price}, ${p.stock} in stock)`).join(' and ') || 'no in-stock items under $100'
    return {
      replyText: `Here are in-stock options under $100: ${list}. Would you like details on either or a quote drafted?`,
      toolCalls: [
        {
          tool: 'recommend_products',
          connector: 'Shopify (Sample)',
          status: 'success',
          summary: `Returned ${under100.length} in-stock recommendations under $100.`,
        },
      ],
    }
  }

  // 6. Default product search + lead capture
  const fallbackLead: SalesLeadRecord | undefined =
    agent.tools.capture_lead !== 'disabled'
      ? {
          id: `LEAD-${Math.floor(910 + Math.random() * 80)}`,
          agentId: agent.id,
          contactName: 'Playground Visitor',
          phone: '+1 555 0199',
          interest: text.slice(0, 60),
          budget: 'Unspecified',
          stage: 'new',
          sourceConversation: `Playground • ${agent.channelName}`,
          createdAt: 'Just now',
        }
      : undefined

  const calls: NonNullable<PlaygroundMessage['toolCalls']> = []
  if (agent.tools.search_products !== 'disabled') {
    calls.push({
      tool: 'search_products',
      connector: 'Shopify (Sample)',
      status: 'success',
      summary: 'Searched sample product catalog (4 normalized SKUs).',
    })
  }
  if (fallbackLead) {
    calls.push({
      tool: 'capture_lead',
      connector: 'HubSpot CRM (Sample)',
      status: 'success',
      summary: `Logged inquiry lead ${fallbackLead.id}.`,
    })
  }

  return {
    replyText: `Thanks for reaching out! I'm ${agent.name}. You can ask me about product availability (e.g. Wireless Earbuds Pro), order status (#WM-1042), recommendations under $100, or request an order draft.`,
    toolCalls: calls,
    newLead: fallbackLead,
  }
}
