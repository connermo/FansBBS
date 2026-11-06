import { beforeEach, expect, it, vi } from 'vitest'
import { revalidatePost } from './postDetails.js'
import { api } from './api.js'
vi.mock('./api.js', () => ({ api: vi.fn() }))
beforeEach(() => { api.mockReset() })
const cached = { id: 1, updated_at: 'v1', body: '很长的正文', preview_image: '/media/image.jpg', like_count: 0 }
it('refreshes metadata without fetching unchanged Markdown', async () => {
  api.mockResolvedValue({ ...cached, body: '', preview_image: '', like_count: 2, comment_count: 3 })
  const post = await revalidatePost(1, cached)
  expect(post).toMatchObject({ body: cached.body, preview_image: cached.preview_image, like_count: 2, comment_count: 3 })
  expect(api).toHaveBeenCalledTimes(1)
  expect(api).toHaveBeenCalledWith('GET', '/api/v1/posts/1/state')
})
it('fetches the body only when its version changes', async () => {
  api.mockResolvedValueOnce({ id: 1, updated_at: 'v2' }).mockResolvedValueOnce({ ...cached, updated_at: 'v2', body: '新正文' })
  expect((await revalidatePost(1, cached)).body).toBe('新正文')
  expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/posts/1')
})
it('never reuses a body when authorization is lost', async () => {
  api.mockRejectedValue(Object.assign(new Error('denied'), { status: 403 }))
  await expect(revalidatePost(1, cached)).rejects.toThrow('denied')
  expect(api).toHaveBeenCalledTimes(1)
})
it('supports rolling deployments without the metadata endpoint', async () => {
  api.mockRejectedValueOnce({ status: 404 }).mockResolvedValueOnce(cached)
  expect(await revalidatePost(1, cached)).toEqual(cached)
})
