import { api } from './api.js'
import { route } from './router.svelte.js'

export const forums = $state({ items: [], loading: true, error: null })

export async function loadForums() {
  forums.loading = true
  forums.error = null
  try {
    forums.items = (await api('GET', '/api/v1/forums')).items
  } catch (err) {
    forums.error = err
  } finally {
    forums.loading = false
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

export const prefs = $state({ sort: storedSort() })

export function setSort(sort) {
  prefs.sort = sort
  try {
    localStorage.setItem('fansbbs.sort', sort)
  } catch {
    // The choice then lasts until the page is closed.
  }
}

// The middle column's post list. source says which posts: all forums, one
// forum, one user's, the visitor's bookmarks, or search results.
export const feed = $state({ key: undefined, source: null, items: [], cursor: '', done: false, loading: false, error: null })

// Only forum and all-posts lists can be sorted; the others have one order.
export const sortable = (kind) => kind === 'all' || kind === 'forum'

// Bumped on every reset, so that a response for a list the visitor has
// already left is dropped.
let generation = 0

export function loadFeed(key, source) {
  generation++
  Object.assign(feed, { key, source, items: [], cursor: '', done: false, loading: false, error: null })
  return loadMore()
}

async function fetchPage(source, cursor) {
  const page = { cursor, limit: 30 }
  switch (source.kind) {
    case 'forum':
      return api('GET', `/api/v1/forums/${source.forumId}/posts`, { query: { ...page, sort: source.sort } })
    case 'user':
      return api('GET', '/api/v1/posts', { query: { ...page, author: source.username } })
    case 'bookmarks':
      return api('GET', '/api/v1/me/bookmarks', { query: page })
    case 'search': {
      if (!source.q) return { items: [] }
      const found = await api('POST', '/api/v1/kb/search', { body: { query: source.q, limit: 40 } })
      // Several fragments of one post become one result, under the best one.
      const posts = new Map()
      for (const hit of found.items) {
        if (!posts.has(hit.post.id)) posts.set(hit.post.id, { ...hit.post, excerpt: plainText(hit.content) })
      }
      return { items: [...posts.values()] }
    }
    default:
      return api('GET', '/api/v1/posts', { query: { ...page, sort: source.sort } })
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
  if (feed.loading || feed.done) return
  const mine = generation
  feed.loading = true
  feed.error = null
  try {
    const page = await fetchPage(feed.source, feed.cursor)
    if (mine !== generation) return
    const seen = new Set(feed.items.map((p) => p.id))
    for (const post of page.items) {
      // The list can be asked for before the server has heard that the open
      // post was read, as on a reload with a post open.
      if (post.id === lastRead && post.id === route.postId && post.viewer) post.viewer.unread = false
    }
    feed.items.push(...page.items.filter((p) => !seen.has(p.id)))
    feed.cursor = page.next_cursor ?? ''
    feed.done = !page.next_cursor
  } catch (err) {
    if (mine === generation) feed.error = err
  } finally {
    if (mine === generation) feed.loading = false
  }
}

export function postAdded(post) {
  const source = feed.source
  if (!source) return
  const fits =
    source.kind === 'all' ||
    (source.kind === 'forum' && source.forumId === post.forum_id) ||
    (source.kind === 'user' && source.username.toLowerCase() === post.author.username.toLowerCase())
  if (!fits || feed.items.some((p) => p.id === post.id)) return
  // Below the pinned posts, which stay on top.
  const at = source.kind === 'forum' ? feed.items.findLastIndex((p) => p.pinned) + 1 : 0
  feed.items.splice(at, 0, { ...post, body: undefined })
}

// Applies changed fields to the post if it is in the list.
export function postChanged(post) {
  const i = feed.items.findIndex((p) => p.id === post.id)
  if (i < 0) return
  if (feed.source.kind === 'forum' && post.forum_id !== undefined && post.forum_id !== feed.source.forumId) {
    feed.items.splice(i, 1) // moved to another forum
    return
  }
  feed.items[i] = { ...feed.items[i], ...post, body: undefined }
}

export function postRemoved(id) {
  const i = feed.items.findIndex((p) => p.id === id)
  if (i >= 0) feed.items.splice(i, 1)
}

// Unread post counts per forum, for the logged-in visitor.
export const unread = $state({ forums: {}, total: 0, notifications: 0 })

let countsLoading = false
let countsStale = false

export async function loadUnread() {
  countsLoading = true
  countsStale = false
  try {
    const counts = await api('GET', '/api/v1/me/unread')
    unread.forums = Object.fromEntries(counts.forums.map((f) => [f.forum_id, f.count]))
    unread.total = counts.total
    unread.notifications = counts.notifications ?? 0
  } catch {
    // The badges are a convenience; the lists still work without them.
  } finally {
    countsLoading = false
  }
  if (countsStale) await loadUnread()
}

export function clearUnread() {
  unread.forums = {}
  unread.total = 0
  unread.notifications = 0
}

// The post most recently marked read from this page.
let lastRead = null

// Called when the visitor opens a post: tells the server, and takes the post
// out of the unread counts at once.
export async function markRead(post) {
  if (!post.viewer?.unread) return
  lastRead = post.id
  post.viewer.unread = false
  const listed = feed.items.find((p) => p.id === post.id)
  if (listed?.viewer) listed.viewer.unread = false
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

export async function markAllRead(forumId) {
  await api('POST', '/api/v1/me/read-all', { body: forumId ? { forum_id: forumId } : {} })
  for (const post of feed.items) {
    if (post.viewer && (!forumId || post.forum_id === forumId)) post.viewer.unread = false
  }
  await loadUnread()
}
