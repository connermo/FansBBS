import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/svelte'
import PostPane from './PostPane.svelte'
import { api, ApiError } from '../lib/api.js'
import { navigate } from '../lib/router.svelte.js'
import { session } from '../lib/session.svelte.js'
import { postMemory } from '../lib/postMemory.js'

vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
const article = { id: 1, forum_id: 2, title: '缓存正文测试', body: '这是已经读过的正文', author: { id: 1, username: 'writer', display_name: '作者' }, created_at: '2026-11-01T00:00:00Z', updated_at: '2026-11-01T00:00:00Z', comment_count: 0, like_count: 0 }
let resolvePost, rejectPost
beforeEach(() => {
  session.user = null
  postMemory.clear()
  Element.prototype.scrollTo = vi.fn()
  api.mockReset().mockImplementation(async (method, path) => {
    if (path === '/api/v1/posts/1') return new Promise((resolve, reject) => { resolvePost = resolve; rejectPost = reject })
    return { items: [] }
  })
  navigate('/p/1')
})
afterEach(cleanup)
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
