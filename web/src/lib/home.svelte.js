// The home page of the forum open, or of the site: its rules, counts and
// the rest of its summary, and its days of the last year. The list of posts
// and the reading pane both show it, so it is loaded once, here.
import { api } from './api.js'
import { zone } from './profile.svelte.js'
import { feedCacheEpoch } from './feed.svelte.js'

// forumId is the forum's, 0 for the site's, or null for no home page. The
// site's also lists the week's liveliest posts.
export const home = $state({ forumId: null, summary: null, days: null, error: null, weekHot: null, updatedAt: 0 })

const listed = 10

// Bumped for each home opened, so late answers for the previous one are
// dropped.
let generation = 0

const base = (forumId) => (forumId ? `/api/v1/forums/${forumId}` : '/api/v1/site')

const snapshots = new Map()
let activeKey = null
function rememberHome() {
  if (!activeKey || !home.summary) return
  snapshots.delete(activeKey)
  snapshots.set(activeKey, { ...$state.snapshot(home), savedAt: home.updatedAt })
  while (snapshots.size > 20) snapshots.delete(snapshots.keys().next().value)
}

export function loadHome(forumId) {
  rememberHome()
  const mine = ++generation
  activeKey = JSON.stringify([forumId, feedCacheEpoch.value, zone()])
  const cached = snapshots.get(activeKey)
  const saved = cached && Date.now() - cached.savedAt < 10 * 60_000 ? cached : null
  Object.assign(home, { forumId, summary: saved?.summary ?? null, days: saved?.days ?? null,
    error: null, updatedAt: saved?.updatedAt ?? 0, weekHot: saved?.weekHot ?? null })
  if (forumId === null) return
  const keep = (field, value) => {
    if (mine !== generation) return
    home[field] = value
    if (field === 'summary') home.updatedAt = Date.now()
    rememberHome()
  }
  if (forumId === 0) {
    api('GET', '/api/v1/posts', { query: { sort: 'hot', period: 'week', limit: listed * 2 } }).then(
      (got) => keep('weekHot', got.items.filter((p) => !p.pinned_globally).slice(0, listed)),
      () => {},
    )
  }
  api('GET', base(forumId) + '/summary').then(
    (loaded) => keep('summary', loaded),
    (err) => {
      if (mine !== generation) return
      if ([401, 403, 404].includes(err.status)) {
        snapshots.delete(activeKey)
        home.summary = home.days = home.weekHot = null
        generation++
      }
      // A temporary failure keeps the cached overview on screen.
      if (!home.summary) home.error = err
    },
  )
  api('GET', base(forumId) + '/calendar', { query: { tz: zone() } }).then(
    (loaded) => keep('days', loaded.days),
    () => {},
  )
}

// setAbout replaces the rules of the home open.
export async function setAbout(about) {
  const forumId = home.forumId
  await api('PUT', base(forumId) + '/about', { body: { about } })
  if (home.forumId === forumId && home.summary) home.summary.about = about
}
