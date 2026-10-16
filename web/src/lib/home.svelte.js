// The home page of the forum open, or of the site: its rules, counts and
// the rest of its summary, and its days of the last year. The list of posts
// and the reading pane both show it, so it is loaded once, here.
import { api } from './api.js'
import { zone } from './profile.svelte.js'

// forumId is the forum's, 0 for the site's, or null for no home page.
export const home = $state({ forumId: null, summary: null, days: null, error: null })

// Bumped for each home opened, so late answers for the previous one are
// dropped.
let generation = 0

const base = (forumId) => (forumId ? `/api/v1/forums/${forumId}` : '/api/v1/site')

export function loadHome(forumId) {
  const mine = ++generation
  Object.assign(home, { forumId, summary: null, days: null, error: null })
  if (forumId === null) return
  api('GET', base(forumId) + '/summary').then(
    (loaded) => mine === generation && (home.summary = loaded),
    (err) => mine === generation && (home.error = err),
  )
  api('GET', base(forumId) + '/calendar', { query: { tz: zone() } }).then(
    (loaded) => mine === generation && (home.days = loaded.days),
    () => {},
  )
}

// setAbout replaces the rules of the home open.
export async function setAbout(about) {
  const forumId = home.forumId
  await api('PUT', base(forumId) + '/about', { body: { about } })
  if (home.forumId === forumId && home.summary) home.summary.about = about
}
