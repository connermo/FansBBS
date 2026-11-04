import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import WritingAssistant from './WritingAssistant.svelte'
import { api } from '../lib/api.js'
import { streamAgent } from '../lib/agentstream.js'
import { session } from '../lib/session.svelte.js'
import { agents } from '../lib/agents.svelte.js'
import { agentMemory } from '../lib/agentMemory.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
vi.mock('../lib/agentstream.js', () => ({ streamAgent: vi.fn() }))

const own = { id: 7, name: '写作伙伴', owner: { id: 1, username: 'author' }, model_name: '测试模型', starters: [] }
let requests
beforeEach(() => {
  localStorage.clear()
  agentMemory.clear()
  session.user = { id: 1, username: 'author' }
  agents.site = { enabled: true, items: [] }
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  Element.prototype.scrollTo = vi.fn()
  requests = []
  api.mockReset().mockImplementation(async (method, path, options) => {
    requests.push({ method, path, options })
    if (path === '/api/v1/agents') return { items: [own, { ...own, id: 8, name: '别人的', owner: { id: 2 } }] }
    if (path === '/api/v1/agents/7') return own
    if (path === '/api/v1/agents/7/chats') return method === 'POST' ? { id: 42 } : { items: [{ id: 99, title: '普通历史对话' }] }
    if (path.endsWith('/messages')) return { items: [], more: false, running: false }
    return { items: [] }
  })
  streamAgent.mockReset().mockImplementation(async (path, body, event) => {
    event('message', { id: 1, role: 'user', body: body.body, status: 'done', attachments: body.attachments })
    event('message', { id: 2, role: 'assistant', body: '建议的正文', status: 'done' })
  })
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

it('starts a separate writing chat, sends the latest draft, and appends only on request', async () => {
  let draft = '第一版'
  const onappend = vi.fn(), onchat = vi.fn(), onavailable = vi.fn()
  const url = location.href
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable, onchat, getContext: () => draft, onappend })
  const input = await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })
  expect(onavailable).toHaveBeenCalledWith(true)
  expect(requests.some((r) => r.path === '/api/v1/agent-chats/99/messages')).toBe(false)
  draft = '最新草稿'
  await fireEvent.input(input, { target: { value: '帮我润色' } })
  await fireEvent.click(screen.getByRole('button', { name: '发送', exact: true }))
  const append = await screen.findByRole('button', { name: '追加到正文' })
  expect(streamAgent.mock.calls[0][1].attachments).toEqual([{ name: '当前文章草稿.md', text: '最新草稿' }])
  expect(onchat).toHaveBeenCalledWith(7, 42)
  expect(location.href).toBe(url)
  expect(onappend).not.toHaveBeenCalled()
  await fireEvent.click(append)
  expect(onappend).toHaveBeenCalledWith('建议的正文')
})

it('restores the chat associated with the draft', async () => {
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), chats: { 7: 42 }, getContext: () => '', onappend: vi.fn() })
  await waitFor(() => expect(requests.some((r) => r.path === '/api/v1/agent-chats/42/messages')).toBe(true))
  expect(requests.some((r) => r.path === '/api/v1/agent-chats/99/messages')).toBe(false)
})

it('does not show a writing assistant for someone without an enabled owned agent', async () => {
  api.mockResolvedValue({ items: [{ ...own, owner: { id: 2 } }, { ...own, disabled: true }] })
  const available = vi.fn()
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable: available, onchat: vi.fn(), getContext: () => '', onappend: vi.fn() })
  await waitFor(() => expect(available).toHaveBeenCalledWith(false))
  expect(screen.queryByRole('complementary', { name: '写作助手' })).toBeNull()
})

it('automatically applies a completed answer to the selection captured when sending', async () => {
  const selection = { mode: 'markdown', from: 2, to: 4, text: '选中', source: '前文选中后文', chars: 2, images: 0 }
  const apply = vi.fn()
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), getContext: () => '选中', onappend: vi.fn(), selection, onapply: apply })
  const input = await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })
  expect(screen.getByRole('status').textContent).toContain('已选择 2 字')
  await fireEvent.input(input, { target: { value: '改写这一段' } })
  await fireEvent.click(screen.getByRole('button', { name: '发送', exact: true }))
  await waitFor(() => expect(apply).toHaveBeenCalledExactlyOnceWith('建议的正文', selection))
  expect(apply.mock.calls[0][1]).not.toBe(selection)
})

it('does not apply a failed or incomplete answer to the article', async () => {
  streamAgent.mockImplementation(async (path, body, event) => {
    event('message', { id: 2, role: 'assistant', body: '尚未完成', status: 'error' })
  })
  const apply = vi.fn()
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), getContext: () => '选中', onappend: vi.fn(), selection: { chars: 2, images: 0 }, onapply: apply })
  const input = await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })
  await fireEvent.input(input, { target: { value: '改写这一段' } })
  await fireEvent.click(screen.getByRole('button', { name: '发送', exact: true }))
  await screen.findByText('回复出错了')
  expect(apply).not.toHaveBeenCalled()
})

it('routes post tool output into the editor instead of asking to publish', async () => {
  const draft = { title: '草稿标题', body: '草稿正文', tags: ['写作'] }
  streamAgent.mockImplementation(async (path, body, event) => {
    event('editor_draft', draft)
    event('message', { id: 2, role: 'assistant', body: '草稿已交给编辑器', status: 'done' })
  })
  const fill = vi.fn()
  render(WritingAssistant, { open: true, onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), getContext: () => '', onappend: vi.fn(), ondraft: fill })
  const input = await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })
  await fireEvent.input(input, { target: { value: '帮我写一篇文章' } })
  await fireEvent.click(screen.getByRole('button', { name: '发送', exact: true }))
  await waitFor(() => expect(fill).toHaveBeenCalledExactlyOnceWith(draft))
  expect(streamAgent.mock.calls[0][0]).toBe('/api/v1/agent-chats/42/messages?editor=1')
  expect(screen.queryByRole('button', { name: '发布', exact: true })).toBeNull()
})

it('resets visible chat history when the article changes even if the sidebar is reused', async () => {
  const original = api.getMockImplementation()
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/agent-chats/42/messages') return { items: [{ id: 2, role: 'assistant', body: '上一篇的聊天记录', status: 'done' }], more: false, running: false }
    return original(method, path, options)
  })
  const props = { open: true, draftId: 'article-one', chats: { 7: 42 }, onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), getContext: () => '', onappend: vi.fn() }
  const view = render(WritingAssistant, props)
  await screen.findByText('上一篇的聊天记录')
  await view.rerender({ ...props, draftId: 'article-two', chats: {} })
  await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })
  expect(screen.queryByText('上一篇的聊天记录')).toBeNull()
})

it('keeps unsent writing input scoped to the article', async () => {
  localStorage.setItem('fansbbs.agent-draft:7:writing:article-one', '第一篇未发送的想法')
  const props = { open: true, draftId: 'article-one', onclose: vi.fn(), onavailable: vi.fn(), onchat: vi.fn(), getContext: () => '', onappend: vi.fn() }
  const view = render(WritingAssistant, props)
  expect((await screen.findByRole('textbox', { name: '给 写作伙伴 发消息' })).value).toBe('第一篇未发送的想法')
  await view.rerender({ ...props, draftId: 'article-two' })
  await waitFor(() => expect(screen.getByRole('textbox', { name: '给 写作伙伴 发消息' }).value).toBe(''))
})
