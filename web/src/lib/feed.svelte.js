import { readContent, writeContent, removeContent, clearContentKind, contentCacheAvailable } from './contentCache.js'
import { postMemory } from './postMemory.js'
import { api } from './api.js'
import { route } from './router.svelte.js'

export const forums = $state({ items: [], groups: [], loading: true, error: null })

// Which forums show depends on who is logged in, so the list is loaded
// again on logging in and out; only the latest load counts.
let forumLoads = 0

export async function loadForums() {
  const load = ++forumLoads
  forums.loading = true
  forums.error = null
  try {
    const saved = contentCacheAvailable() ? await readContent('forums', 'all', 10 * 60_000) : null
    if (load !== forumLoads) return
    if (saved && Array.isArray(saved.items)) {
      forums.items = saved.items
      forums.groups = saved.groups ?? []
      forums.loading = false
    }
    const { items, groups } = await api('GET', '/api/v1/forums')
    if (load === forumLoads) {
      forums.items = items
      forums.groups = groups ?? []
      writeContent('forums', 'all', { items, groups: groups ?? [] })
    }
  } catch (err) {
    if (load === forumLoads) {
      forums.error = err
      if ([401, 403, 404].includes(err.status)) {
        forums.items = []; forums.groups = []
        removeContent('forums', 'all')
      }
    }
  } finally {
    if (load === forumLoads) forums.loading = false
  }
}

export const sorts = [
  ['active', '最新回复'],
  ['newest', '最新发布'],
  ['hot', '热门'],
]

function storedSort() {
  try {
    const sort = localStorage.getItem('fansbbs.sort')
    return sorts.some(([value]) => value === sort) ? sort : 'active'
  } catch {
    return 'active'
  }
}

// filter is 'all' or 'unread': the latter shows only posts the visitor has
// not read, in lists that can be sorted.
function storedFilter() {
  try {
    return localStorage.getItem('fansbbs.filter') === 'unread' ? 'unread' : 'all'
  } catch {
    return 'all'
  }
}

// How far back the hot list looks.
export const periods = [
  ['day', '今天'],
  ['week', '本周'],
  ['month', '本月'],
  ['year', '今年'],
  ['all', '全部时间'],
]

function storedPeriod() {
  try {
    const period = localStorage.getItem('fansbbs.period')
    return periods.some(([value]) => value === period) ? period : 'all'
  } catch {
    return 'all'
  }
}

export const prefs = $state({ sort: storedSort(), filter: storedFilter(), period: storedPeriod() })

export function setPeriod(period) {
  prefs.period = period
  try {
    localStorage.setItem('fansbbs.period', period)
  } catch {
    // See setSort.
  }
}

export function setSort(sort) {
  prefs.sort = sort
  try {
    localStorage.setItem('fansbbs.sort', sort)
  } catch {
    // The choice then lasts until the page is closed.
  }
}

export function setFilter(filter) {
  prefs.filter = filter
  try {
    localStorage.setItem('fansbbs.filter', filter)
  } catch {
    // See setSort.
  }
}

// The middle column's post list. source says which posts: all forums, one
// forum, one user's, the visitor's bookmarks, the posts of whom they
// follow, or search results.
export const feed = $state({ key: undefined, source: null, items: [], cursor: '', done: false, loading: false, refreshing: false, refreshError: null, ready: false, updatedAt: 0, scrollTop: 0, added: [], error: null })

// Only forum and all-posts lists can be sorted; the others have one order.
export const sortable = (kind) => kind === 'all' || kind === 'forum' || kind === 'tag'

// Bounded snapshots survive reloads in an account-scoped browser cache.
// Account changes discard snapshots and any in-flight responses.
export const feedCacheEpoch = $state({ value: 0 })
const snapshots = new Map()
const cacheLimit = 20
const cacheAge = 10 * 60_000
let generation = 0
let activeCacheKey = null
let revision = 0

function rememberFeed() {
  if (!activeCacheKey || !feed.ready) return
  snapshots.delete(activeCacheKey)
  const saved = { ...$state.snapshot(feed), savedAt: feed.updatedAt }
  snapshots.set(activeCacheKey, saved)
  writeContent('feed', activeCacheKey, saved)
  while (snapshots.size > cacheLimit) snapshots.delete(snapshots.keys().next().value)
}

export function clearFeedCache() {
  forumLoads++
  forums.items = []; forums.groups = []; forums.loading = true; forums.error = null
  generation++
  feedCacheEpoch.value++
  snapshots.clear()
  clearContentKind('feed')
  activeCacheKey = null
  lastRead = null
  Object.assign(feed, { key: undefined, source: null, items: [], cursor: '', done: false,
    loading: false, refreshing: false, refreshError: null, ready: false, updatedAt: 0, scrollTop: 0, added: [], error: null })
}

export function setFeedScroll(top) { feed.scrollTop = top }

export async function loadFeed(key, source) {
  rememberFeed()
  generation++
  activeCacheKey = JSON.stringify([key, source])
  const cached = snapshots.get(activeCacheKey)
  let fresh = cached && Date.now() - cached.savedAt < cacheAge ? cached : null
  const mine = generation
  if (!fresh && contentCacheAvailable()) {
    Object.assign(feed, { key, source, items: [], ready: false, loading: true, refreshing: false, error: null })
    const saved = await readContent('feed', activeCacheKey, cacheAge)
    if (mine !== generation) return
    if (saved && Array.isArray(saved.items) && Date.now() - saved.savedAt < cacheAge) fresh = saved
  }
  Object.assign(feed, { key, source, items: fresh?.items ?? [], cursor: fresh?.cursor ?? '', done: fresh?.done ?? false,
    loading: false, refreshing: false, refreshError: null, ready: !!fresh, updatedAt: fresh?.updatedAt ?? 0, scrollTop: fresh?.scrollTop ?? 0, added: [], error: null })
  return fresh ? refreshFeed() : loadMore()
}

function keepOpenPostRead(items) {
  for (const post of items) {
    if (post.id === lastRead && post.id === route.postId && post.viewer) post.viewer.unread = false
  }
}

// Revalidate the loaded window, including its pagination cursor. Replacing
// just the first page would leave stale rows and gaps where replies reorder it.
export async function refreshFeed() {
  if (!feed.source || feed.loading || feed.refreshing) return
  const mine = generation
  const changed = revision
  const source = feed.source
  const wanted = Math.max(1, feed.items.length)
  const previous = new Map(feed.items.map((p) => [p.id, p]))
  feed.refreshing = true
  feed.refreshError = null
  try {
    const items = []
    const seen = new Set()
    const cursors = new Set()
    let cursor = ''
    do {
      const page = await fetchPage(source, cursor)
      if (mine !== generation || changed !== revision) return
      for (const post of page.items) if (!seen.has(post.id)) { seen.add(post.id); items.push(post) }
      cursor = page.next_cursor ?? ''
      if (cursors.has(cursor)) break
      cursors.add(cursor)
    } while (cursor && items.length < wanted)
    keepOpenPostRead(items)
    feed.added = items.filter((p) => !previous.has(p.id)).map((p) => p.id)
    feed.items = items.map((p) => {
      const old = previous.get(p.id)
      return old && JSON.stringify(old) === JSON.stringify(p) ? old : p
    })
    feed.cursor = cursor
    feed.done = !cursor
    feed.ready = true
    feed.updatedAt = Date.now()
    feed.error = null
    rememberFeed()
  } catch (err) {
    if (mine !== generation) return
    if ([401, 403, 404].includes(err.status)) {
      snapshots.delete(activeCacheKey)
      removeContent('feed', activeCacheKey)
      feed.items = []
      feed.ready = false
      feed.cursor = ''
      feed.done = false
      feed.error = err
    } else feed.refreshError = err
  } finally {
    if (mine === generation) feed.refreshing = false
  }
}

async function fetchPage(source, cursor) {
  const page = { cursor, limit: 30, period: source.sort === 'hot' && source.period !== 'all' ? source.period : undefined }
  // Only sent when on: a visitor's list has no read state.
  const unread = source.unread ? true : undefined
  switch (source.kind) {
    case 'forum':
      return api('GET', `/api/v1/forums/${source.forumId}/posts`, { query: { ...page, sort: source.sort, unread } })
    case 'user':
      return api('GET', '/api/v1/posts', { query: { ...page, author: source.username } })
    case 'tag':
      return api('GET', '/api/v1/posts', { query: { ...page, tag: source.tag, sort: source.sort, unread } })
    case 'bookmarks':
      return api('GET', '/api/v1/me/bookmarks', { query: page })
    case 'following':
      return api('GET', '/api/v1/posts', { query: { ...page, following: true } })
    case 'search': {
      if (!source.q) return { items: [] }
      // all: posts left out of the knowledge base are still the site's.
      const found = await api('POST', '/api/v1/kb/search', { body: { query: source.q, limit: 40, forum_id: source.forumId ?? undefined, all: true } })
      // Several fragments of one post become one result, under the best one.
      const posts = new Map()
      for (const hit of found.items) {
        if (!posts.has(hit.post.id)) posts.set(hit.post.id, { ...hit.post, excerpt: plainText(hit.content) })
      }
      return { items: [...posts.values()] }
    }
    default:
      return api('GET', '/api/v1/posts', { query: { ...page, sort: source.sort, unread } })
  }
}

// Markdown fragment to one line of text, for a search result.
function plainText(markdown) {
  return markdown
    .replace(/```[^\n]*\n?/g, '')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[#>*_`~|]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 140)
}

export async function loadMore() {
  if (!feed.source || feed.loading || feed.refreshing || feed.done) return
  const mine = generation
  feed.loading = true
  feed.error = null
  try {
    const page = await fetchPage(feed.source, feed.cursor)
    if (mine !== generation) return
    const seen = new Set(feed.items.map((p) => p.id))
    keepOpenPostRead(page.items)
    feed.items.push(...page.items.filter((p) => !seen.has(p.id)))
    feed.cursor = page.next_cursor ?? ''
    feed.done = !page.next_cursor
    feed.ready = true
    feed.updatedAt = Date.now()
    rememberFeed()
  } catch (err) {
    if (mine === generation) feed.error = err
  } finally {
    if (mine === generation) feed.loading = false
  }
}

export function postAdded(post) {
  revision++
  snapshots.clear()
  clearContentKind('feed')
  const source = feed.source
  if (!source) return
  const fits =
    source.kind === 'all' ||
    (source.kind === 'forum' && source.forumId === post.forum_id) ||
    (source.kind === 'user' && source.username.toLowerCase() === post.author.username.toLowerCase()) ||
    (source.kind === 'tag' && post.tags?.some((t) => t.toLowerCase() === source.tag.toLowerCase()))
  if (!fits || feed.items.some((p) => p.id === post.id)) return
  // Below the pinned posts, which stay on top.
  const at = source.kind === 'forum' ? feed.items.findLastIndex((p) => p.pinned) + 1 : 0
  feed.items.splice(at, 0, { ...post, body: undefined })
  rememberFeed()
}

// Applies changed fields to the post if it is in the list.
export function postChanged(post) {
  postMemory.patch($state.snapshot(post))
  revision++
  snapshots.clear()
  clearContentKind('feed')
  const i = feed.items.findIndex((p) => p.id === post.id)
  if (i < 0) return
  if (feed.source.kind === 'forum' && post.forum_id !== undefined && post.forum_id !== feed.source.forumId) {
    feed.items.splice(i, 1) // moved to another forum
    return
  }
  feed.items[i] = { ...feed.items[i], ...post, body: undefined }
  rememberFeed()
}

export function postRemoved(id) {
  postMemory.remove(id)
  revision++
  snapshots.clear()
  clearContentKind('feed')
  const i = feed.items.findIndex((p) => p.id === id)
  if (i >= 0) feed.items.splice(i, 1)
  rememberFeed()
}

// Unread post counts per forum, for the logged-in visitor.
// tags counts by tag id; a post counts under each of its tags.
export const unread = $state({ forums: {}, tags: {}, total: 0, notifications: 0, messages: 0, review: 0, agents: 0 })

let countsLoading = false
let countsStale = false

export async function loadUnread() {
  countsLoading = true
  countsStale = false
  try {
    const counts = await api('GET', '/api/v1/me/unread')
    unread.forums = Object.fromEntries(counts.forums.map((f) => [f.forum_id, f.count]))
    unread.tags = Object.fromEntries((counts.tags ?? []).map((t) => [t.tag_id, t.count]))
    unread.total = counts.total
    unread.notifications = counts.notifications ?? 0
    unread.messages = counts.messages ?? 0
    unread.review = counts.review ?? 0
    unread.agents = counts.agents ?? 0
  } catch {
    // The badges are a convenience; the lists still work without them.
  } finally {
    countsLoading = false
  }
  if (countsStale) await loadUnread()
}

export function clearUnread() {
  unread.forums = {}
  unread.tags = {}
  unread.total = 0
  unread.notifications = 0
  unread.messages = 0
  unread.review = 0
  unread.agents = 0
  watches.forums = {}
}

// Forums the visitor watches or has muted; the rest are normal.
export const watches = $state({ forums: {} })

export async function loadWatches() {
  try {
    const result = await api('GET', '/api/v1/me/watches')
    watches.forums = Object.fromEntries(result.forums.map((f) => [f.forum_id, f.level]))
  } catch {
    // Shown as normal until it loads.
  }
}

export async function watchForum(forumId, level) {
  await api('PUT', `/api/v1/forums/${forumId}/watch`, { body: { level } })
  if (level === 'normal') delete watches.forums[forumId]
  else watches.forums[forumId] = level
  // Muting a forum takes its posts out of the unread counts, and back.
  await loadUnread()
}

// The post most recently marked read from this page.
let lastRead = null

// Called when the visitor opens a post: tells the server, and takes the post
// out of the unread counts at once.
export async function markRead(post) {
  if (!post.viewer?.unread) return
  lastRead = post.id
  for (const saved of snapshots.values()) {
    const cached = saved.items.find((p) => p.id === post.id)
    if (cached?.viewer) cached.viewer.unread = false
  }
  post.viewer.unread = false
  const listed = feed.items.find((p) => p.id === post.id)
  if (listed?.viewer) listed.viewer.unread = false
  rememberFeed()
  if (unread.forums[post.forum_id] > 0) {
    unread.forums[post.forum_id]--
    unread.total--
  }
  try {
    await api('POST', `/api/v1/posts/${post.id}/read`)
    // Counts asked for before the server knew of this still include the
    // post, and may have arrived after the adjustment above.
    if (countsLoading) countsStale = true
    else loadUnread()
  } catch {
    // It stays unread on the server and shows up again on the next load.
  }
}

// Marks every post read, in one forum or everywhere. Returns what the server
// says was done, to hand back to undoReadAll. Posts in view stay in the list,
// shown as read.
export async function markAllRead(forumId) {
  const done = await api('POST', '/api/v1/me/read-all', { body: forumId ? { forum_id: forumId } : {} })
  for (const post of feed.items) {
    if (post.viewer && (!forumId || post.forum_id === forumId)) post.viewer.unread = false
  }
  for (const saved of snapshots.values()) for (const post of saved.items) {
    if (post.viewer && (!forumId || post.forum_id === forumId)) post.viewer.unread = false
  }
  await loadUnread()
  return done
}

export async function undoReadAll(done) {
  await api('POST', '/api/v1/me/read-all/undo', { body: done })
  snapshots.clear()
  clearContentKind('feed')
  await loadUnread()
  // Which posts are unread again is the server's to say.
  if (feed.source) loadFeed(feed.key, feed.source)
}

// Puts a post back among the unread, until it is opened again.
export async function markUnread(post) {
  await api('DELETE', `/api/v1/posts/${post.id}/read`)
  if (lastRead === post.id) lastRead = null
  for (const saved of snapshots.values()) {
    const cached = saved.items.find((p) => p.id === post.id)
    if (cached?.viewer) cached.viewer.unread = true
  }
  post.viewer = { ...post.viewer, unread: true }
  const listed = feed.items.find((p) => p.id === post.id)
  if (listed?.viewer) listed.viewer.unread = true
  await loadUnread()
}
