import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/svelte'
import AgentPane from './AgentPane.svelte'
import { api } from '../lib/api.js'
import { session } from '../lib/session.svelte.js'
import { agents } from '../lib/agents.svelte.js'
import { agentMemory } from '../lib/agentMemory.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
let queue
beforeEach(() => {
  localStorage.clear()
  agentMemory.clear()
  session.user = { id: 1, username: 'owner' }
  agents.site = { items: [], enabled: true }
  queue = []
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} unobserve() {} })
  vi.stubGlobal('matchMedia', () => ({ matches: false }))
  Element.prototype.scrollTo = vi.fn()
  api.mockReset().mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/agents/1') return { id: 1, name: '助手', owner: session.user, settings: {}, model_name: '测试模型' }
    if (path === '/api/v1/agents/1/chats') return { items: [{ id: 2, title: '执行中的对话' }] }
    if (path.endsWith('/messages')) return { items: [{ id: 1, role: 'user', body: '原任务', created_at: new Date().toISOString() }], running: true }
    if (path.endsWith('/instructions') && method === 'GET') return { items: queue }
    if (path.endsWith('/instructions') && method === 'POST') {
      const q = { ...options.body, id: 3, status: 'pending' }
      queue = [q]
      return q
    }
    if (path.endsWith('/instructions/3') && method === 'PUT') { queue = [{ ...queue[0], body: options.body.body }]; return queue[0] }
    if (path.endsWith('/instructions/3') && method === 'DELETE') { queue = []; return }
    return { items: [] }
  })
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

it('queues an instruction during a run and lets the user edit or withdraw it', async () => {
  render(AgentPane, { embeddedAgentId: 1, initialChatId: 2 })
  const input = await screen.findByPlaceholderText('回复 助手…')
  await fireEvent.input(input, { target: { value: '补上手机端' } })
  await fireEvent.click(await screen.findByRole('button', { name: '补充指令', exact: true }))
  await screen.findByText('补充指令 · 等待接收')
  expect(api).toHaveBeenCalledWith('POST', '/api/v1/agent-chats/2/instructions', { body: { body: '补上手机端', attachments: [], interrupt: false } })
  await fireEvent.click(screen.getByRole('button', { name: '修改', exact: true }))
  await fireEvent.input(screen.getByLabelText('修改补充指令'), { target: { value: '只处理手机端' } })
  await fireEvent.click(screen.getByRole('button', { name: '保存', exact: true }))
  await screen.findByText('只处理手机端')
  await fireEvent.click(screen.getByRole('button', { name: '撤回', exact: true }))
  await waitFor(() => expect(screen.queryByText('补充指令 · 等待接收')).toBeNull())
})
it('offers stop-and-send while keeping the stop action available', async () => {
  render(AgentPane, { embeddedAgentId: 1, initialChatId: 2 })
  const input = await screen.findByPlaceholderText('回复 助手…')
  await fireEvent.input(input, { target: { value: '换个方向' } })
  expect(screen.getByRole('button', { name: '停止', exact: true })).toBeTruthy()
  await fireEvent.click(screen.getByRole('button', { name: '停止并发送' }))
  await screen.findByText('停止并发送 · 等待接收')
  expect(api).toHaveBeenCalledWith('POST', '/api/v1/agent-chats/2/instructions', { body: { body: '换个方向', attachments: [], interrupt: true } })
})
