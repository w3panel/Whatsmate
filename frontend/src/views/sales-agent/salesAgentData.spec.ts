import { describe, it, expect } from 'vitest'
import {
  INITIAL_TOOL_CATALOG,
  createInitialAgents,
  simulateSalesAgentTurn,
} from './salesAgentData'

describe('salesAgentData', () => {
  it('provides the Smart Sales Assistant demo agent and 10 initial tools', () => {
    const agents = createInitialAgents()
    const primary = agents[0]

    expect(primary.name).toBe('Smart Sales Assistant')
    expect(primary.businessType).toBe('ecommerce')
    expect(primary.channelName).toBe('Main Business Number')
    expect(primary.status).toBe('active')
    expect(primary.orderApprovalRequired).toBe(true)
    expect(primary.tools.prepare_order).toBe('approval_required')
    expect(INITIAL_TOOL_CATALOG).toHaveLength(10)
  })

  it('queues a pending approval draft and lead when order creation is tested', () => {
    const [agent] = createInitialAgents()
    const outcome = simulateSalesAgentTurn('Order 2x Smart Watch Sport', agent, 'ai_sales_agent')

    expect(outcome.newApproval).toBeDefined()
    expect(outcome.newApproval?.status).toBe('pending')
    expect(outcome.newApproval?.quantity).toBe(2)
    expect(outcome.newLead).toBeDefined()
    expect(outcome.toolCalls.some(c => c.tool === 'request_order_approval' && c.status === 'approval_queued')).toBe(true)
  })

  it('blocks inventory queries when get_inventory is disabled', () => {
    const [agent] = createInitialAgents()
    agent.tools.get_inventory = 'disabled'

    const outcome = simulateSalesAgentTurn('Is Wireless Earbuds Pro in stock?', agent, 'ai_sales_agent')

    expect(outcome.toolCalls).toHaveLength(1)
    expect(outcome.toolCalls[0].tool).toBe('get_inventory')
    expect(outcome.toolCalls[0].status).toBe('blocked')
    expect(outcome.replyText.toLowerCase()).toContain('disabled')
  })

  it('triggers human handover and pauses subsequent AI replies when human owns conversation', () => {
    const [agent] = createInitialAgents()
    const handover = simulateSalesAgentTurn('I want to speak with a human agent', agent, 'ai_sales_agent')

    expect(handover.handoverTriggered).toBe(true)
    expect(handover.toolCalls[0].tool).toBe('request_human_handover')

    const followUp = simulateSalesAgentTurn('Do you have Wireless Earbuds Pro in stock?', agent, 'human_handover')
    expect(followUp.toolCalls).toHaveLength(0)
    expect(followUp.replyText.toLowerCase()).toContain('paused')
  })
})
