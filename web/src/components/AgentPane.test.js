import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent, waitFor, within } from '@testing-library/svelte'
import AgentPane from './AgentPane.svelte'
import { api } from '../lib/api.js'
import { session } from '../lib/session.svelte.js'
import { agents } from '../lib/agents.svelte.js'
import { agentMemory } from '../lib/agentMemory.js'
import { navigate } from '../lib/router.svelte.js'
import { streamAgent } from '../lib/agentstream.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
vi.mock('../lib/agentstream.js', async (original) => ({ ...await original(), streamAgent: vi.fn() }))
let queue
beforeEach(() => {
  streamAgent.mockReset()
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

it('shows which topics are unread and distinguishes their execution states', async () => {
  const base = api.getMockImplementation()
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/agents/1/chats') return { items: [
      { id: 2, title: '执行中的对话', unread: false, status: 'running', last_message_at: new Date().toISOString() },
      { id: 3, title: '后台更新', unread: true, status: 'awaiting', last_received_id: 9, last_message_at: new Date().toISOString() },
      { id: 4, title: '失败的话题', unread: true, status: 'error', last_received_id: 10, last_message_at: new Date().toISOString() },
    ] }
    return base(method, path, options)
  })
  navigate('/agents/1/c/2')
  render(AgentPane)
  const awaiting = (await screen.findByText('后台更新')).closest('.row')
  expect(within(awaiting).getByText('未读')).toBeTruthy()
  expect(within(awaiting).getByText('待确认')).toBeTruthy()
  expect(within(awaiting).getByRole('img', { name: '有未读消息' })).toBeTruthy()
  const failed = screen.getByText('失败的话题').closest('.row')
  expect(within(failed).getByText('出错')).toBeTruthy()
})
it('clears a read topic after acknowledgement without hiding a newer unread answer', async () => {
  const base = api.getMockImplementation()
  let acknowledge
  let lastReceived = 10
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/agents/1/chats') return { items: [{ id: 2, title: '当前未读', unread: true, status: 'idle', last_received_id: lastReceived, last_message_at: new Date().toISOString() }] }
    if (path.endsWith('/messages')) return { items: [{ id: 10, role: 'assistant', status: 'done', body: '读取完成', created_at: new Date().toISOString() }], running: false }
    if (path.endsWith('/read') && method === 'POST') return new Promise((resolve) => { acknowledge = resolve })
    return base(method, path, options)
  })
  navigate('/agents/1/c/2')
  render(AgentPane)
  const row = (await screen.findByTitle('当前未读')).closest('.row')
  await waitFor(() => expect(acknowledge).toBeTypeOf('function'))
  expect(within(row).getByText('未读')).toBeTruthy()
  acknowledge()
  await waitFor(() => expect(within(row).queryByText('未读')).toBeNull())
  agents.version++
  await waitFor(() => expect(api.mock.calls.filter(([method, path]) => method === 'GET' && path === '/api/v1/agents/1/chats').length).toBeGreaterThan(1))
  expect(within(row).queryByText('未读')).toBeNull()
  lastReceived = 11
  agents.version++
  await within(row).findByText('未读')
})

it('collapses tool calls across rounds without hiding pending confirmation actions', async () => {
  const base = api.getMockImplementation()
  const at = new Date().toISOString()
  const call = (id, name, args = {}) => ({ id, type: 'function', function: { name, arguments: JSON.stringify(args) } })
  api.mockImplementation(async (method, path, options) => {
    if (path.endsWith('/messages')) return { running: false, items: [
      { id: 1, role: 'user', body: '查资料再发帖', status: 'done', created_at: at },
      { id: 2, role: 'assistant', reasoning: '第一轮推理', body: '', status: 'done', tool_calls: [call('same', 'list_forums')], created_at: at },
      { id: 3, role: 'tool', tool_call_id: 'same', body: '{"items":[]}', status: 'done', created_at: at },
      { id: 4, role: 'assistant', reasoning: '第二轮推理', body: '继续查询', status: 'done', tool_calls: [call('same', 'search_knowledge', { query: '社区' })], created_at: at },
      { id: 5, role: 'tool', tool_call_id: 'same', body: '{"error":"测试失败"}', status: 'done', created_at: at },
      { id: 6, role: 'assistant', reasoning: '第三轮推理', body: '', status: 'awaiting', tool_calls: [call('publish', 'create_post', { forum_id: 1, title: '请检查', body: '草稿正文' })], created_at: at },
    ] }
    return base(method, path, options)
  })
  navigate('/agents/1/c/2')
  render(AgentPane)
  const summary = await screen.findByText(/工具调用/)
  expect(summary.textContent).toMatch(/工具调用\s*2\s*次/)
  expect(summary.textContent).toMatch(/1\s*项失败/)
  const group = summary.closest('details.tool-group')
  expect(document.querySelectorAll('details.tool-group')).toHaveLength(1)
  expect(group.open).toBe(false)
  expect(document.querySelectorAll('li.agent > details.thinking')).toHaveLength(0)
  expect(group.querySelectorAll('details.thinking')).toHaveLength(3)
  expect(summary.textContent).toMatch(/^思考过程/)
  expect(screen.getByText('继续查询')).toBeTruthy()
  expect(screen.getByRole('button', { name: '发布', exact: true })).toBeTruthy()
  await fireEvent.click(summary.closest('summary'))
  expect(group.querySelectorAll('details.tool')).toHaveLength(2)
  expect(screen.getByText('请检查')).toBeTruthy()
})

it('can return to the newest topic after creating it and switching away', async () => {
  const base = api.getMockImplementation()
  const at = new Date().toISOString()
  const oldChat = { id: 2, title: '旧话题', status: 'idle', last_message_at: at }
  const newChat = { id: 3, title: '新话题', status: 'idle', last_message_at: at }
  let created = false
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/agents/1/chats' && method === 'GET') return { items: created ? [newChat, oldChat] : [oldChat] }
    if (path === '/api/v1/agents/1/chats' && method === 'POST') { created = true; return newChat }
    if (path.endsWith('/messages')) return { items: [{ id: path.includes('/3/') ? 31 : 21, role: 'assistant', status: 'done', body: path.includes('/3/') ? '新话题内容' : '旧话题内容', created_at: at }], running: false }
    return base(method, path, options)
  })
  streamAgent.mockImplementation(async (path, body, onEvent) => {
    onEvent('message', { id: 30, role: 'user', body: body.body, status: 'done', created_at: at })
    onEvent('message', { id: 31, role: 'assistant', body: '新话题内容', status: 'done', created_at: at })
  })
  navigate('/agents/1/c/2')
  render(AgentPane)
  await screen.findByText('旧话题内容')
  const history = screen.getByRole('complementary', { name: '历史话题' })
  await fireEvent.click(within(history).getByRole('button', { name: '新对话' }))
  const input = await screen.findByPlaceholderText('给 助手 发消息')
  await fireEvent.input(input, { target: { value: '创建一个新话题' } })
  await fireEvent.keyDown(input, { key: 'Enter' })
  await screen.findByText('新话题内容')
  expect(api.mock.calls.filter(([method, path]) => method === 'GET' && path === '/api/v1/agent-chats/3/messages')).toHaveLength(0)
  await fireEvent.click(within(history).getByRole('link', { name: /旧话题/ }))
  await screen.findByText('旧话题内容')
  await fireEvent.click(within(history).getByRole('link', { name: /新话题/ }))
  await screen.findByText('新话题内容')
  await waitFor(() => expect(api.mock.calls.filter(([method, path]) => method === 'GET' && path === '/api/v1/agent-chats/3/messages')).toHaveLength(1))
})

it('keeps pending image generation visible without an empty thinking group', async () => {
  const base = api.getMockImplementation()
  api.mockImplementation(async (method, path, options) => {
    if (path.endsWith('/messages')) return { running: true, items: [{ id: 2, role: 'assistant', image_generated: true, status: 'streaming', body: '', created_at: new Date().toISOString() }] }
    return base(method, path, options)
  })
  render(AgentPane, { embeddedAgentId: 1, initialChatId: 2 })
  await screen.findByText('正在生成图片…')
  expect(document.querySelectorAll('details.tool-group')).toHaveLength(0)
})
