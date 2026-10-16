// The user whose page is open: who they are, their badges, what their
// profile counts, and their days of the last year. The list of posts and
// the reading pane both show it, so it is loaded once, here.
import { api } from './api.js'
import { session } from './session.svelte.js'

export const profile = $state({ username: '', user: null, badges: [], summary: null, days: null, missing: false })

// Bumped for each user opened, so late answers for the previous one are
// dropped.
let generation = 0

// zone is the visitor's time zone, the days of calendars are counted in.
export function zone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

// loadProfile loads the user named, or forgets the last one for none.
export function loadProfile(username) {
  const mine = ++generation
  Object.assign(profile, { username: username ?? '', user: null, badges: [], summary: null, days: null, missing: false })
  if (!username) return
  const path = `/api/v1/users/${encodeURIComponent(username)}`
  const keep = (field) => (loaded) => {
    if (mine === generation) profile[field] = loaded
  }
  api('GET', path).then(keep('user'), (err) => {
    if (mine === generation && err.status === 404) profile.missing = true
  })
  // The page reads well enough without the rest.
  const quiet = () => {}
  api('GET', path + '/badges').then((loaded) => keep('badges')(loaded.items), quiet)
  api('GET', path + '/summary').then(keep('summary'), quiet)
  api('GET', path + '/calendar', { query: { tz: zone() } }).then((loaded) => keep('days')(loaded.days), quiet)
}

export async function setFollow(on) {
  const username = profile.username
  await api(on ? 'PUT' : 'DELETE', `/api/v1/users/${encodeURIComponent(username)}/follow`)
  if (profile.username === username && profile.summary && profile.summary.followed !== on) {
    profile.summary.followed = on
    profile.summary.followers += on ? 1 : -1
  }
}

// The visitor's own pinned posts, loaded when first asked for.
export const pins = $state({ ids: null, user: 0 })

export async function loadPins() {
  const user = session.user?.id ?? 0
  if (!user || (pins.ids && pins.user === user)) return
  const got = await api('GET', '/api/v1/me/pins')
  Object.assign(pins, { ids: got.post_ids, user })
}

export const maxPins = 3

// togglePin pins the post to the visitor's profile, last, or unpins it.
export async function togglePin(postId) {
  await loadPins()
  const ids = pins.ids.includes(postId) ? pins.ids.filter((id) => id !== postId) : [...pins.ids, postId]
  const got = await api('PUT', '/api/v1/me/pins', { body: { post_ids: ids } })
  pins.ids = got.post_ids
  if (profile.username && session.user && profile.username.toLowerCase() === session.user.username.toLowerCase()) {
    api('GET', `/api/v1/users/${encodeURIComponent(profile.username)}/summary`).then(
      (loaded) => (profile.summary = loaded),
      () => {},
    )
  }
  return pins.ids.includes(postId)
}
