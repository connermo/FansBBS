import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import PostPane from './PostPane.svelte'
import { api, ApiError } from '../lib/api.js'
import { navigate } from '../lib/router.svelte.js'
import { session } from '../lib/session.svelte.js'
import { postMemory } from '../lib/postMemory.js'
import { streamAgent } from '../lib/agentstream.js'
import { agentMemory } from '../lib/agentMemory.js'
import { agents } from '../lib/agents.svelte.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
vi.mock('../lib/agentstream.js', () => ({ streamAgent: vi.fn() }))
const article = { id: 1, forum_id: 2, title: '缓存正文测试', body: '这是已经读过的正文', author: { id: 1, username: 'writer', display_name: '作者' }, created_at: '2026-11-01T00:00:00Z', updated_at: '2026-11-01T00:00:00Z', comment_count: 0, like_count: 0 }
let resolvePost, rejectPost
beforeEach(() => {
  session.user = null
  postMemory.clear()
  agentMemory.clear()
  localStorage.clear()
  agents.site = { enabled: true, items: [] }
  streamAgent.mockReset()
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  HTMLDialogElement.prototype.showModal = function () { this.open = true }
  HTMLDialogElement.prototype.close = function () { this.open = false }

  Element.prototype.scrollTo = vi.fn()
  api.mockReset().mockImplementation(async (method, path) => {
    if (path === '/api/v1/posts/1') return new Promise((resolve, reject) => { resolvePost = resolve; rejectPost = reject })
    return { items: [] }
  })
  navigate('/p/1')
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })
it('shows the same cached post immediately from another list, then updates in place', async () => {
  render(PostPane)
  await waitFor(() => expect(resolvePost).toBeTypeOf('function'))
  resolvePost(article)
  await screen.findByRole('heading', { name: article.title })
  navigate('/f/2')
  await waitFor(() => expect(screen.queryByRole('heading', { name: article.title })).toBeNull())
  navigate('/f/2/p/1')
  await screen.findByRole('heading', { name: article.title })
  expect(screen.queryByLabelText('加载中')).toBeNull()
  resolvePost({ ...article, title: '更新后的标题' })
  await screen.findByRole('heading', { name: '更新后的标题' })
})
it('removes cached content when background validation denies access', async () => {
  postMemory.set(article)
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  rejectPost(new ApiError(403, 'forbidden', '无权访问'))
  await screen.findByText('无权访问')
  expect(screen.queryByRole('heading', { name: article.title })).toBeNull()
  expect(postMemory.get(1)).toBeNull()
})

function assistantSetup(ownerId = 1) {
  session.user = { id: 1, username: 'writer', role: 'user' }
  const own = { id: 7, name: '帖子伙伴', owner: { id: 1 }, model_name: '模型', starters: [] }
  let current = { ...article, author: { ...article.author, id: ownerId } }
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/posts/1') {
      if (method === 'PATCH') current = { ...current, ...options.body, updated_at: '2026-11-18T00:00:00Z' }
      return current
    }
    if (path === '/api/v1/agents') return { items: [own] }
    if (path === '/api/v1/agents/7') return own
    if (path === '/api/v1/agents/7/chats') return method === 'POST' ? { id: 42 } : { items: [] }
    return { items: [], more: false, running: false }
  })
  streamAgent.mockImplementation(async (path, body, event) => {
    event('message', { id: 1, role: 'user', body: body.body, status: 'done' })
    event('message', { id: 2, role: 'assistant', body: '修改后的正文', status: 'done' })
  })
  return { update: (value) => current = { ...current, ...value } }
}

it('opens an embedded post chat, includes the current post, and saves a reviewed answer', async () => {
  assistantSetup()
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  const input = await screen.findByRole('textbox', { name: '给 帖子伙伴 发消息' }, { timeout: 5000 })
  await fireEvent.input(input, { target: { value: '帮我改写' } })
  await fireEvent.click(within(screen.getByRole('complementary', { name: '帖子助手' })).getByRole('button', { name: '发送', exact: true }))
  await fireEvent.click(await screen.findByRole('button', { name: '修改帖子', exact: true }))
  expect(streamAgent.mock.calls[0][0]).toContain('editor=1')
  expect(streamAgent.mock.calls[0][1].attachments[0].text).toContain(article.body)
  expect(location.pathname).toBe('/p/1')
  expect(api.mock.calls.some(([method]) => method === 'PATCH')).toBe(false)
  await fireEvent.click(await screen.findByRole('button', { name: '保存修改' }))
  await waitFor(() => expect(api.mock.calls.some(([method, path, options]) => method === 'PATCH' && path === '/api/v1/posts/1' && options.body.body === '修改后的正文')).toBe(true))
  await waitFor(() => expect(screen.queryByRole('dialog', { name: '检查 Agent 修改' })).toBeNull())
  await fireEvent.input(input, { target: { value: '再解释一下最新内容' } })
  await fireEvent.click(within(screen.getByRole('complementary', { name: '帖子助手' })).getByRole('button', { name: '发送', exact: true }))
  await waitFor(() => expect(streamAgent).toHaveBeenCalledTimes(2))
  expect(streamAgent.mock.calls[1][1].attachments[0].text).toContain('修改后的正文')
  expect(api.mock.calls.filter(([method, path]) => method === 'POST' && path === '/api/v1/agents/7/chats')).toHaveLength(1)

})

it('does not offer post changes to a reader without edit permission', async () => {
  assistantSetup(2)
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  const input = await screen.findByRole('textbox', { name: '给 帖子伙伴 发消息' }, { timeout: 5000 })
  await fireEvent.input(input, { target: { value: '解释这篇帖子' } })
  await fireEvent.click(within(screen.getByRole('complementary', { name: '帖子助手' })).getByRole('button', { name: '发送', exact: true }))
  await screen.findByText('修改后的正文')
  expect(screen.queryByRole('button', { name: '修改帖子', exact: true })).toBeNull()
  expect(streamAgent.mock.calls[0][1].attachments[0].text).toContain('用户没有编辑权限')
})

it('keeps the chosen Agent and open state across posts while restoring each post’s chat', async () => {
  assistantSetup()
  const other = { ...article, id: 2, title: '第二篇帖子', body: '第二篇的正文' }
  const firstAgent = (await api('GET', '/api/v1/agents')).items[0]
  const chosen = { ...firstAgent, id: 9, name: '另一个助手' }
  const fallback = api.getMockImplementation()
  let nextChat = 73
  let loadOther
  api.mockImplementation(async (method, path, options) => {
    if (path === '/api/v1/posts/2') return new Promise((resolve) => { loadOther = resolve })
    if (path === '/api/v1/agents') return { items: [firstAgent, chosen] }
    if (path === '/api/v1/agents/9') return chosen
    if (method === 'POST' && path === '/api/v1/agents/9/chats') return { id: nextChat++ }
    if (path === '/api/v1/agent-chats/73/messages') return { items: [{ id: 2, role: 'assistant', body: '第一篇的聊天记录', status: 'done' }], more: false, running: false }
    return fallback(method, path, options)
  })
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  await fireEvent.click(await screen.findByRole('button', { name: '帖子 Agent：帖子伙伴' }))
  await fireEvent.click(screen.getByRole('option', { name: chosen.name }))
  async function send() {
    const input = await screen.findByRole('textbox', { name: '给 另一个助手 发消息' })
    await fireEvent.input(input, { target: { value: '解释这篇帖子' } })
    await fireEvent.click(within(input.form).getByRole('button', { name: '发送', exact: true }))
  }
  await send()
  await waitFor(() => expect(streamAgent).toHaveBeenCalledTimes(1))
  const sidebar = screen.getByRole('complementary', { name: '帖子助手' })
  navigate('/p/2')
  await screen.findByText('正在加载帖子…')
  expect(screen.getByRole('complementary', { name: '帖子助手' })).toBe(sidebar)
  expect(screen.queryByRole('textbox', { name: '给 另一个助手 发消息' })).toBeNull()
  loadOther(other)
  await screen.findByRole('heading', { name: other.title })
  expect(screen.getByRole('complementary', { name: '帖子助手' })).toBe(sidebar)
  await send()
  await waitFor(() => expect(streamAgent).toHaveBeenCalledTimes(2))
  expect(streamAgent.mock.calls[1][0]).toContain('/agent-chats/74/messages')
  expect(streamAgent.mock.calls[1][1].attachments[0].text).toContain(other.body)
  navigate('/p/1')
  await screen.findByText('第一篇的聊天记录')
  await fireEvent.click(screen.getByRole('button', { name: '收起帖子助手' }))
  navigate('/p/2')
  await screen.findByRole('heading', { name: other.title })
  expect(screen.getByRole('button', { name: '呼出 Agent' }).getAttribute('aria-expanded')).toBe('false')
  expect(sidebar.classList.contains('closed')).toBe(true)
})

it('keeps a modification candidate without overwriting a newer post', async () => {
  const source = assistantSetup()
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  const input = await screen.findByRole('textbox', { name: '给 帖子伙伴 发消息' }, { timeout: 5000 })
  await fireEvent.input(input, { target: { value: '改写' } })
  await fireEvent.click(within(screen.getByRole('complementary', { name: '帖子助手' })).getByRole('button', { name: '发送', exact: true }))
  await fireEvent.click(await screen.findByRole('button', { name: '修改帖子', exact: true }))
  source.update({ updated_at: '2026-11-19T00:00:00Z' })
  await fireEvent.click(await screen.findByRole('button', { name: '保存修改' }))
  await screen.findByRole('alert')
  expect(api.mock.calls.some(([method]) => method === 'PATCH')).toBe(false)
})

it('passes an Agent tool modification into review, including title and tags', async () => {
  assistantSetup()
  streamAgent.mockImplementation(async (path, body, event) => {
    event('editor_draft', { title: '修改标题', body: '完整修改稿', tags: ['AI'] })
    event('message', { id: 2, role: 'assistant', body: '修改稿已准备好', status: 'done' })
  })
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  const input = await screen.findByRole('textbox', { name: '给 帖子伙伴 发消息' }, { timeout: 5000 })
  await fireEvent.input(input, { target: { value: '修改标题和标签' } })
  await fireEvent.click(within(screen.getByRole('complementary', { name: '帖子助手' })).getByRole('button', { name: '发送', exact: true }))
  const dialog = await screen.findByRole('dialog', { name: '检查 Agent 修改' })
  expect(within(dialog).getByRole('textbox', { name: '标题', exact: true }).value).toBe('修改标题')
  expect(within(dialog).getByRole('textbox', { name: '正文（Markdown）' }).value).toBe('完整修改稿')
  expect(api.mock.calls.some(([method]) => method === 'PATCH')).toBe(false)
})

it('keeps the post visible and offers guidance when the user has no Agent', async () => {
  assistantSetup()
  const fallback = api.getMockImplementation()
  api.mockImplementation((method, path, options) => path === '/api/v1/agents' ? Promise.resolve({ items: [] }) : fallback(method, path, options))
  render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  await fireEvent.click(screen.getByRole('button', { name: '呼出 Agent' }))
  await waitFor(() => expect(screen.getByRole('button', { name: '呼出 Agent' }).getAttribute('aria-expanded')).toBe('false'))
  expect(screen.queryByRole('complementary', { name: '帖子助手' })).toBeNull()
})

it('shows a like before the server replies and restores it on failure', async () => {
  session.user = { id: 2, username: 'reader', role: 'user' }
  let fail
  api.mockImplementation(async (method, path) => {
    if (path === '/api/v1/posts/1') return { ...article }
    if (path === '/api/v1/posts/1/like') return new Promise((_, reject) => { fail = reject })
    return { items: [] }
  })
  const { container } = render(PostPane)
  await screen.findByRole('heading', { name: article.title })
  const button = container.querySelector('.actions-row .like')
  await fireEvent.click(button)
  expect(button.getAttribute('aria-pressed')).toBe('true')
  expect(button.querySelector('.num').textContent).toBe('1')
  expect(container.querySelector('.likers a')?.getAttribute('href')).toBe('/u/reader')
  fail(new Error('offline'))
  await waitFor(() => expect(button.getAttribute('aria-pressed')).toBe('false'))
  expect(button.querySelector('.num')).toBeNull()
  expect(container.querySelector('.likers')).toBeNull()
})

it('keeps the avatar preview capped and restores the last face on a quick undo', async () => {
  session.user = { id: 21, username: 'reader', role: 'user' }
  const people = Array.from({ length: 10 }, (_, id) => ({ id: id + 1, username: 'user' + id }))
  const first = Promise.withResolvers()
  api.mockImplementation(async (method, path) => {
    if (path === '/api/v1/posts/1') return { ...article, like_count: 10 }
    if (path.endsWith('/likers')) return { items: people }
    if (path.endsWith('/like')) return method === 'PUT' ? first.promise : { liked: false, like_count: 10 }
    return { items: [] }
  })
  const { container } = render(PostPane)
  const faces = () => Array.from(container.querySelectorAll('.likers a'), a => a.getAttribute('href'))
  const original = people.map(user => '/u/' + user.username)
  await waitFor(() => expect(faces()).toEqual(original))
  const button = container.querySelector('.actions-row .like')
  await fireEvent.click(button)
  expect(faces()).toEqual(['/u/reader', ...original.slice(0, 9)])
  await fireEvent.click(button)
  expect(faces()).toEqual(original)
  first.resolve({ liked: true, like_count: 11 })
  await waitFor(() => expect(api).toHaveBeenCalledWith('DELETE', '/api/v1/posts/1/like'))
  expect(faces()).toEqual(original)
})
