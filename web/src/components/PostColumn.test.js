import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/svelte'
import PostColumn from './PostColumn.svelte'
import { api } from '../lib/api.js'
import { feed, clearFeedCache, setFilter } from '../lib/feed.svelte.js'
import { navigate } from '../lib/router.svelte.js'
import { session } from '../lib/session.svelte.js'
vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
const post = (id) => ({ id, forum_id: 1, title: `帖子 ${id}`, author: { id: 1, username: 'alice', display_name: 'Alice' }, created_at: '2026-11-01T00:00:00Z', comment_count: 0, like_count: 0 })
beforeEach(() => {
  clearFeedCache(); session.user = null; navigate('/')
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }))
  vi.stubGlobal('IntersectionObserver', class { observe() {} disconnect() {} })
  Element.prototype.scrollTo = vi.fn()
  api.mockReset().mockImplementation(async (method, path) => path === '/api/v1/posts' ? { items: [post(2), post(1)] } : { items: [], days: [] })
})
afterEach(() => { cleanup(); setFilter('all'); vi.unstubAllGlobals() })
it('does not measure untouched rows, but preserves a scrolled anchor when posts arrive', async () => {
  const { container } = render(PostColumn)
  await screen.findByText('帖子 2')
  expect(Element.prototype.scrollTo).not.toHaveBeenCalled()
  const scroller = container.querySelector('.list')
  const read = vi.fn(() => ({ top: 0, bottom: 100 }))
  scroller.getBoundingClientRect = read
  for (const row of container.querySelectorAll('[data-post-id]')) row.getBoundingClientRect = () => ({ top: 0, bottom: 100 })
  feed.items = [post(3), ...feed.items]
  await screen.findByText('帖子 3')
  expect(read).not.toHaveBeenCalled()
  scroller.scrollTop = 100
  await fireEvent.scroll(scroller)
  const row = container.querySelector('[data-post-id="3"]')
  row.getBoundingClientRect = () => ({ top: 0, bottom: 100 })
  Object.defineProperty(row, 'offsetTop', { get: () => [...row.parentElement.children].indexOf(row) * 100 })
  feed.items = [post(4), ...feed.items]
  await screen.findByText('帖子 4')
  await waitFor(() => expect(read).toHaveBeenCalled())
  expect(scroller.scrollTop).toBe(200)
  navigate('/f/1')
  await waitFor(() => expect(Element.prototype.scrollTo).toHaveBeenCalledWith(0, 0))
})

it('lets a signed-in reader cancel the unread filter from a forum with results', async () => {
  session.user = { id: 1, username: 'alice' }
  navigate('/f/1')
  api.mockImplementation(async (method, path, options) => path === '/api/v1/forums/1/posts'
    ? { items: options.query.unread ? [post(2)] : [post(2), post(1)] }
    : { items: [], days: [] })

  render(PostColumn)
  await screen.findByText('帖子 1')
  expect(screen.queryByRole('button', { name: '取消只看未读' })).toBeNull()
  await fireEvent.click(screen.getByRole('button', { name: '排序' }))
  await fireEvent.click(screen.getByRole('menuitemradio', { name: '只看未读' }))
  const clearFilter = await screen.findByRole('button', { name: '取消只看未读' })
  await waitFor(() => expect(screen.queryByText('帖子 1')).toBeNull())
  expect(screen.getByText('帖子 2')).toBeTruthy()
  await fireEvent.click(clearFilter)
  await screen.findByText('帖子 1')
  expect(screen.queryByRole('button', { name: '取消只看未读' })).toBeNull()
})
