import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AgentHome from './AgentHome.svelte'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('AgentHome', () => {
  it('switches the 30-day chart between message counts and daily token usage', async () => {
    const json = (body) =>
      new Response(JSON.stringify(body), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      })

    vi.stubGlobal(
      'fetch',
      vi.fn((input) => {
        const url = String(input)
        if (url.startsWith('/api/v1/me/agent-overview')) {
          return Promise.resolve(
            json({
              agents: 1,
              public: 1,
              chats_30d: 2,
              messages_30d: 5,
              tokens_30d: 15000,
              others_people_30d: 1,
              others_messages_30d: 2,
              posts: 1,
              comments: 0,
              days: [
                { date: '2026-11-30', mine: 1, others: 0, mine_tokens: 4000, others_tokens: 0 },
                { date: '2026-12-01', mine: 2, others: 1, mine_tokens: 12000, others_tokens: 3000 },
                { date: '2026-12-02', mine: 3, others: 1, mine_tokens: 20000, others_tokens: 5000 },
              ],
              mine: [],
              activity: [],
            }),
          )
        }
        if (url === '/api/v1/me/agent-usage') {
          return Promise.resolve(json({ tokens_used: 20000, tokens_limit: 200000, unlimited: false }))
        }
        return Promise.resolve(json({}))
      }),
    )

    render(AgentHome)

    await waitFor(() => {
      expect(screen.getByRole('img', { name: '近 30 天每天的消息数' })).toBeTruthy()
    })
    expect(screen.getByText('我发给 Agent 的消息')).toBeTruthy()
    expect(screen.getByText('别人发给我的 Agent 的消息')).toBeTruthy()

    await fireEvent.click(screen.getByRole('tab', { name: 'Token 用量' }))

    expect(screen.getByRole('img', { name: '近 30 天每天消耗的 Token 用量' })).toBeTruthy()
    expect(screen.getByText('2.5 万')).toBeTruthy()
    expect(screen.getByText('我使用 Agent 消耗的 tokens')).toBeTruthy()
    expect(screen.getByText('别人使用我的 Agent 消耗的 tokens')).toBeTruthy()
  })
})
