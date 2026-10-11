import { api } from './api.js'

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

// The middle column's post list. forumId null means all forums.
export const feed = $state({ forumId: undefined, items: [], cursor: '', done: false, loading: false, error: null })

// Bumped on every reset, so that a response for a list the visitor has
// already left is dropped.
let generation = 0

export function loadFeed(forumId) {
  generation++
  Object.assign(feed, { forumId, items: [], cursor: '', done: false, loading: false, error: null })
  return loadMore()
}

export async function loadMore() {
  if (feed.loading || feed.done) return
  const mine = generation
  feed.loading = true
  feed.error = null
  try {
    const path = feed.forumId ? `/api/v1/forums/${feed.forumId}/posts` : '/api/v1/posts'
    const page = await api('GET', path, { query: { cursor: feed.cursor, limit: 30 } })
    if (mine !== generation) return
    const seen = new Set(feed.items.map((p) => p.id))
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
  if (feed.forumId === undefined) return
  if (feed.forumId === null || feed.forumId === post.forum_id) feed.items.unshift(post)
}

export function postChanged(post) {
  const i = feed.items.findIndex((p) => p.id === post.id)
  if (i >= 0) feed.items[i] = { ...feed.items[i], ...post, body: undefined }
}

export function postRemoved(id) {
  const i = feed.items.findIndex((p) => p.id === id)
  if (i >= 0) feed.items.splice(i, 1)
}
