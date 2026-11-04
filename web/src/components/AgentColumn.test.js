import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/svelte'
import AgentColumn from './AgentColumn.svelte'
import { api } from '../lib/api.js'
import { session } from '../lib/session.svelte.js'
import { agents, agentsChanged } from '../lib/agents.svelte.js'
import { unread } from '../lib/feed.svelte.js'
import { agentMemory } from '../lib/agentMemory.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
let pending
beforeEach(() => {
  pending = 0
  sessionStorage.clear()
  agentMemory.clear()
  session.user = { id: 1, username: 'owner' }
  agents.answering = {}
  unread.agents = 0
  vi.stubGlobal('IntersectionObserver', class { observe() {} disconnect() {} })
  api.mockReset().mockImplementation(async (method, path) => {
    if (path === '/api/v1/agents') return { items: [{ id: 7, name: '助手', owner: { id: 1, username: 'owner' }, status: 'idle', awaiting_chats: pending }] }
    if (path === '/api/v1/me/unread') return { forums: [], total: 0, agents: pending }
    if (path === '/api/v1/llm-models') return { enabled: true, public: true, items: [] }
    return { items: [] }
  })
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })
it('updates menu counts from zero and keeps pending badges independent of running state', async () => {
  render(AgentColumn)
  await screen.findByText('助手')
  pending = 2
  agents.answering[7] = true
  agentsChanged()
  await screen.findByLabelText('2 个话题待确认')
  await waitFor(() => expect(unread.agents).toBe(2))
  expect(screen.getByLabelText('回复中')).toBeTruthy()
  pending = 0
  delete agents.answering[7]
  agentsChanged()
  await waitFor(() => expect(screen.queryByLabelText('2 个话题待确认')).toBeNull())
  await waitFor(() => expect(unread.agents).toBe(0))
})
