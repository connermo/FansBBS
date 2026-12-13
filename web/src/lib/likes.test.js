import { afterEach, expect, it, vi } from 'vitest'
import { toggleItemLike } from './likes.js'
import { api } from './api.js'
import { session } from './session.svelte.js'
import { toast } from './ui.svelte.js'

vi.mock('./api.js', () => ({ api: vi.fn() }))
vi.mock('./session.svelte.js', () => ({ session: { user: { id: 1 } } }))
vi.mock('./ui.svelte.js', () => ({ toast: vi.fn() }))

afterEach(() => {
  vi.resetAllMocks()
  session.user = { id: 1 }
})

it('previews rapid comment clicks and serializes requests using the latest confirmed count', async () => {
  const comment = { id: 7, like_count: 3, viewer: { liked: false } }
  const first = Promise.withResolvers()
  const second = Promise.withResolvers()
  api.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
  const done = toggleItemLike('comments', comment)
  expect(comment.like_count).toBe(4)
  expect(comment.viewer.liked).toBe(true)
  toggleItemLike('comments', comment)
  expect(comment.like_count).toBe(3)
  expect(comment.viewer.liked).toBe(false)
  expect(api).toHaveBeenCalledTimes(1)
  first.resolve({ liked: true, like_count: 6 })
  await vi.waitFor(() => expect(api).toHaveBeenLastCalledWith('DELETE', '/api/v1/comments/7/like'))
  expect(comment.like_count).toBe(5)
  second.reject(new Error('offline'))
  await done
  expect(comment.like_count).toBe(6)
  expect(comment.viewer.liked).toBe(true)
  expect(toast).toHaveBeenCalledWith('offline')
})

it('coalesces redundant writes and preserves unrelated viewer fields', async () => {
  const post = { id: 4, like_count: 1, viewer: { liked: true, bookmarked: true } }
  api.mockResolvedValue({ liked: false, like_count: 2 })
  const done = toggleItemLike('posts', post)
  expect(post.like_count).toBe(0)
  toggleItemLike('posts', post)
  toggleItemLike('posts', post)
  await done
  expect(api).toHaveBeenCalledTimes(1)
  expect(post.like_count).toBe(2)
  expect(post.viewer).toEqual({ liked: false, bookmarked: true })
})

it('does not send queued writes as a different user', async () => {
  const post = { id: 4, like_count: 0 }
  api.mockResolvedValue({ liked: true, like_count: 1 })
  const done = toggleItemLike('posts', post)
  toggleItemLike('posts', post)
  session.user = { id: 2 }
  await done
  expect(api).toHaveBeenCalledTimes(1)
})
