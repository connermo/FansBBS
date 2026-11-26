import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('./api.js', () => ({ api: vi.fn() }))

const { api } = await import('./api.js')
const { navigate } = await import('./router.svelte.js')
const {
  feed,
  unread,
  prefs,
  setFilter,
  loadFeed,
  loadMore,
  refreshFeed,
  clearFeedCache,
  setFeedScroll,
  postAdded,
  postChanged,
  postRemoved,
  markRead,
  markAllRead,
  undoReadAll,
  markUnread,
  loadUnread,
  clearUnread,
  sortable,
} = await import('./feed.svelte.js')

const post = (id, fields = {}) => ({ id, forum_id: 1, title: `帖子 ${id}`, author: { username: 'alice' }, ...fields })
const ids = () => feed.items.map((p) => p.id)

// Answers each request from a table of path → response.
function serve(routes) {
  api.mockImplementation(async (method, path) => {
    const answer = routes[`${method} ${path}`]
    if (answer === undefined) throw new Error(`unexpected ${method} ${path}`)
    return typeof answer === 'function' ? answer() : answer
  })
}

describe('feed', () => {
  beforeEach(() => {
    clearFeedCache()
    api.mockReset()
    clearUnread()
    navigate('/')
  })

  it('asks the right endpoint for each kind of list', async () => {
    api.mockResolvedValue({ items: [] })
    await loadFeed('a', { kind: 'all', sort: 'hot' })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/posts', { query: { cursor: '', limit: 30, sort: 'hot' } })
    await loadFeed('f', { kind: 'forum', forumId: 4, sort: 'active' })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/forums/4/posts', { query: { cursor: '', limit: 30, sort: 'active' } })
    await loadFeed('u', { kind: 'user', username: 'bob' })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/posts', { query: { cursor: '', limit: 30, author: 'bob' } })
    await loadFeed('b', { kind: 'bookmarks' })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/me/bookmarks', { query: { cursor: '', limit: 30 } })
  })

  it('loads page after page until the last, skipping repeats', async () => {
    api.mockResolvedValueOnce({ items: [post(3), post(2)], next_cursor: 'c1' })
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    expect(feed).toMatchObject({ cursor: 'c1', done: false, loading: false })

    // A post that moved down between the two requests comes back again.
    api.mockResolvedValueOnce({ items: [post(2), post(1)] })
    await loadMore()
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/posts', { query: { cursor: 'c1', limit: 30, sort: 'newest' } })
    expect(ids()).toEqual([3, 2, 1])
    expect(feed.done).toBe(true)

    await loadMore()
    expect(api).toHaveBeenCalledTimes(2)
  })

  it('keeps the error and lets the page be asked for again', async () => {
    api.mockRejectedValueOnce(new Error('boom'))
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    expect(feed.error.message).toBe('boom')
    expect(feed.loading).toBe(false)
    api.mockResolvedValueOnce({ items: [post(1)] })
    await loadMore()
    expect(feed.error).toBeNull()
    expect(ids()).toEqual([1])
  })

  it('drops the answer for a list the visitor has left', async () => {
    let finish
    api.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)))
    const slow = loadFeed('old', { kind: 'forum', forumId: 1, sort: 'newest' })
    api.mockResolvedValueOnce({ items: [post(9, { forum_id: 2 })] })
    await loadFeed('new', { kind: 'forum', forumId: 2, sort: 'newest' })
    finish({ items: [post(1)] })
    await slow
    expect(feed.key).toBe('new')
    expect(ids()).toEqual([9])
  })

  it('shows search hits once per post, with a plain excerpt', async () => {
    api.mockResolvedValueOnce({
      items: [
        { post: post(5), content: '## 用法\n\n运行 `uname -m`，见[文档](https://example.com)。' },
        { post: post(5), content: '同一篇的另一段' },
        { post: post(6), content: '```sh\nls\n```' },
      ],
    })
    await loadFeed('s', { kind: 'search', q: 'uname' })
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/kb/search', { body: { query: 'uname', limit: 40, all: true } })
    expect(ids()).toEqual([5, 6])
    expect(feed.items[0].excerpt).toBe('用法 运行 uname -m，见文档。')
    expect(feed.items[1].excerpt).toBe('ls')
    expect(feed.done).toBe(true)
  })

  it('does not search for nothing', async () => {
    await loadFeed('s', { kind: 'search', q: '' })
    expect(api).not.toHaveBeenCalled()
    expect(feed.items).toEqual([])
  })

  it('puts a new post where it belongs, once', async () => {
    api.mockResolvedValueOnce({ items: [post(3, { pinned: true }), post(2)] })
    await loadFeed('f', { kind: 'forum', forumId: 1, sort: 'newest' })

    postAdded(post(7, { body: '正文' }))
    expect(ids()).toEqual([3, 7, 2]) // under the pinned post
    expect(feed.items[1].body).toBeUndefined()
    postAdded(post(7))
    expect(ids()).toEqual([3, 7, 2])
    postAdded(post(8, { forum_id: 2 })) // another forum's
    expect(ids()).toEqual([3, 7, 2])

    api.mockResolvedValueOnce({ items: [post(3, { pinned: true })] })
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    postAdded(post(8, { forum_id: 2 }))
    expect(ids()).toEqual([8, 3])

    api.mockResolvedValueOnce({ items: [] })
    await loadFeed('u', { kind: 'user', username: 'Alice' })
    postAdded(post(9))
    postAdded(post(10, { author: { username: 'bob' } }))
    expect(ids()).toEqual([9])

    api.mockResolvedValueOnce({ items: [] })
    await loadFeed('b', { kind: 'bookmarks' })
    postAdded(post(11))
    expect(ids()).toEqual([])
  })

  it('applies changes to a listed post and drops one moved away', async () => {
    api.mockResolvedValueOnce({ items: [post(2), post(1)] })
    await loadFeed('f', { kind: 'forum', forumId: 1, sort: 'newest' })
    postChanged({ id: 1, like_count: 4 })
    expect(feed.items[1]).toMatchObject({ id: 1, title: '帖子 1', like_count: 4 })
    postChanged({ id: 99, like_count: 1 })
    postChanged({ id: 2, forum_id: 5 })
    expect(ids()).toEqual([1])
    postRemoved(1)
    postRemoved(1)
    expect(ids()).toEqual([])
  })

  it('counts unread posts and takes one off when a post is read', async () => {
    serve({
      'GET /api/v1/me/unread': { forums: [{ forum_id: 1, count: 2 }, { forum_id: 2, count: 1 }], total: 3, notifications: 4 },
      'GET /api/v1/posts': { items: [post(1, { viewer: { unread: true } })] },
      'POST /api/v1/posts/1/read': null,
    })
    await loadUnread()
    expect(unread).toMatchObject({ forums: { 1: 2, 2: 1 }, total: 3, notifications: 4 })
    await loadFeed('a', { kind: 'all', sort: 'newest' })

    const opened = post(1, { viewer: { unread: true } })
    const done = markRead(opened)
    // At once, before the server answers.
    expect(opened.viewer.unread).toBe(false)
    expect(feed.items[0].viewer.unread).toBe(false)
    expect(unread).toMatchObject({ forums: { 1: 1, 2: 1 }, total: 2 })
    await done
    expect(api).toHaveBeenCalledWith('POST', '/api/v1/posts/1/read')

    api.mockClear()
    await markRead(opened)
    expect(api).not.toHaveBeenCalled()
  })

  it('keeps the open post read when the list arrives after it was read', async () => {
    serve({ 'POST /api/v1/posts/1/read': null, 'GET /api/v1/me/unread': { forums: [], total: 0 } })
    navigate('/p/1')
    await markRead(post(1, { viewer: { unread: true } }))
    // The list was asked for before the server knew.
    api.mockResolvedValueOnce({ items: [post(1, { viewer: { unread: true } }), post(2, { viewer: { unread: true } })] })
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    expect(feed.items.map((p) => p.viewer.unread)).toEqual([false, true])
  })

  it('marks a forum, or everything, as read', async () => {
    serve({
      'GET /api/v1/posts': { items: [post(1, { viewer: { unread: true } }), post(2, { forum_id: 2, viewer: { unread: true } })] },
      'POST /api/v1/me/read-all': null,
      'GET /api/v1/me/unread': { forums: [], total: 0 },
    })
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    await markAllRead(2)
    expect(api).toHaveBeenCalledWith('POST', '/api/v1/me/read-all', { body: { forum_id: 2 } })
    expect(feed.items.map((p) => p.viewer.unread)).toEqual([true, false])
    await markAllRead()
    expect(api).toHaveBeenCalledWith('POST', '/api/v1/me/read-all', { body: {} })
    expect(feed.items.map((p) => p.viewer.unread)).toEqual([false, false])
  })

  it('asks for unread posts only when the filter is on and keeps the choice in memory', async () => {
    api.mockResolvedValue({ items: [] })
    await loadFeed('a', { kind: 'all', sort: 'active', unread: true })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/posts', { query: { cursor: '', limit: 30, sort: 'active', unread: true } })
    await loadFeed('f', { kind: 'forum', forumId: 4, sort: 'newest', unread: true })
    expect(api).toHaveBeenLastCalledWith('GET', '/api/v1/forums/4/posts', { query: { cursor: '', limit: 30, sort: 'newest', unread: true } })
    localStorage.removeItem('fansbbs.filter')
    setFilter('unread')
    expect(prefs.filter).toBe('unread')
    expect(localStorage.getItem('fansbbs.filter')).toBeNull()
    setFilter('all')
    expect(prefs.filter).toBe('all')
  })

  it('hands back what mark-all-read did, and undoes it', async () => {
    const done = { forum_id: 0, marked: 2, post_ids: [7] }
    serve({
      'GET /api/v1/posts': { items: [post(1, { viewer: { unread: true } })] },
      'POST /api/v1/me/read-all': done,
      'POST /api/v1/me/read-all/undo': null,
      'GET /api/v1/me/unread': { forums: [], total: 0 },
    })
    await loadFeed('a', { kind: 'all', sort: 'newest', unread: true })
    expect(await markAllRead()).toEqual(done)
    // Still listed, now as read.
    expect(feed.items.map((p) => [p.id, p.viewer.unread])).toEqual([[1, false]])
    await undoReadAll(done)
    expect(api).toHaveBeenCalledWith('POST', '/api/v1/me/read-all/undo', { body: done })
    await vi.waitFor(() => expect(feed.items[0]?.viewer.unread).toBe(true))
  })

  it('marks a read post unread again', async () => {
    serve({
      'GET /api/v1/posts': { items: [post(1, { viewer: { unread: false } })] },
      'DELETE /api/v1/posts/1/read': null,
      'GET /api/v1/me/unread': { forums: [{ forum_id: 1, count: 1 }], total: 1 },
    })
    await loadFeed('a', { kind: 'all', sort: 'newest' })
    const open = post(1, { viewer: { unread: false, liked: true } })
    await markUnread(open)
    expect(open.viewer).toEqual({ unread: true, liked: true })
    expect(feed.items[0].viewer.unread).toBe(true)
    expect(unread.total).toBe(1)
  })

  it('sorts only the lists that have more than one order', () => {
    expect(['all', 'forum', 'user', 'bookmarks', 'search'].filter(sortable)).toEqual(['all', 'forum'])
  })
})


describe('cached navigation and background updates', () => {
  beforeEach(() => { clearFeedCache(); api.mockReset() })
  const a = { kind: 'forum', forumId: 1, sort: 'active' }
  const b = { kind: 'forum', forumId: 2, sort: 'active' }

  it('restores cached rows and scroll before the network answers, then reconciles changes', async () => {
    api.mockResolvedValueOnce({ items: [post(2), post(1)] })
    await loadFeed('a', a)
    setFeedScroll(420)
    api.mockResolvedValueOnce({ items: [post(9)] })
    await loadFeed('b', b)
    let finish
    api.mockReturnValueOnce(new Promise((resolve) => finish = resolve))
    const pending = loadFeed('a', a)
    expect(ids()).toEqual([2, 1])
    expect(feed).toMatchObject({ scrollTop: 420, refreshing: true, loading: false })
    finish({ items: [post(3), post(2, { comment_count: 7 })] })
    await pending
    expect(ids()).toEqual([3, 2])
    expect(feed.items[1].comment_count).toBe(7)
    expect(feed.added).toEqual([3])
    expect(feed.refreshing).toBe(false)
  })

  it('preserves cached content on network failure but discards it when access is denied', async () => {
    api.mockResolvedValueOnce({ items: [post(1)] })
    await loadFeed('a', a)
    api.mockRejectedValueOnce(new Error('offline'))
    await loadFeed('a', a)
    expect(ids()).toEqual([1])
    expect(feed.error).toBeNull()
    expect(feed.refreshError.message).toBe('offline')
    api.mockRejectedValueOnce(Object.assign(new Error('forbidden'), { status: 403 }))
    await refreshFeed()
    expect(ids()).toEqual([])
    expect(feed.error.status).toBe(403)
  })

  it('refreshes all loaded pages and uses their new cursor without duplicate rows', async () => {
    api.mockResolvedValueOnce({ items: [post(4), post(3)], next_cursor: 'old' })
    await loadFeed('a', a)
    api.mockResolvedValueOnce({ items: [post(2), post(1)], next_cursor: 'old-tail' })
    await loadMore()
    api.mockResolvedValueOnce({ items: [post(5), post(4)], next_cursor: 'fresh' })
    api.mockResolvedValueOnce({ items: [post(3), post(2)], next_cursor: 'fresh-tail' })
    await refreshFeed()
    expect(ids()).toEqual([5, 4, 3, 2])
    expect(feed.cursor).toBe('fresh-tail')
    api.mockResolvedValueOnce({ items: [post(2), post(1)] })
    await loadMore()
    expect(ids()).toEqual([5, 4, 3, 2, 1])
    expect(api.mock.calls.at(-1)[2].query.cursor).toBe('fresh-tail')
  })

  it('drops late refreshes after switching boards and clears cache across sessions', async () => {
    api.mockResolvedValueOnce({ items: [post(1)] })
    await loadFeed('a', a)
    let finish
    api.mockReturnValueOnce(new Promise((resolve) => finish = resolve))
    const pending = refreshFeed()
    api.mockResolvedValueOnce({ items: [post(9)] })
    await loadFeed('b', b)
    finish({ items: [post(2)] })
    await pending
    expect(ids()).toEqual([9])
    clearFeedCache()
    api.mockReturnValueOnce(new Promise(() => {}))
    loadFeed('a', a)
    expect(feed.items).toEqual([])
    expect(feed.loading).toBe(true)
    clearFeedCache()
  })

  it('does not let an old response resurrect content after a local deletion', async () => {
    api.mockResolvedValueOnce({ items: [post(1)] })
    await loadFeed('a', a)
    let finish
    api.mockReturnValueOnce(new Promise((resolve) => finish = resolve))
    const pending = refreshFeed()
    postRemoved(1)
    finish({ items: [post(1)] })
    await pending
    expect(ids()).toEqual([])
  })

  it('expires old snapshots instead of briefly showing outdated posts', async () => {
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000)
    api.mockResolvedValueOnce({ items: [post(1)] })
    await loadFeed('a', a)
    now.mockReturnValue(1000 + 11 * 60_000)
    api.mockReturnValueOnce(new Promise(() => {}))
    loadFeed('a', a)
    expect(feed.items).toEqual([])
    expect(feed.loading).toBe(true)
    clearFeedCache()
    now.mockRestore()
  })
})
