import { api } from './api.js'
import { cacheScope, readSiteSnapshot, writeSiteSnapshot, allowAnonymousContent } from './contentCache.js'

// How the site is set up, as far as the UI needs to know. Loaded once at
// start; the defaults hold until then.
export const site = $state({ registration: 'open', mail: false, needs_setup: false, loaded: false })

let generation = 0
export async function loadSite() {
  const mine = ++generation, owner = cacheScope()
  if (!site.loaded) {
    const saved = readSiteSnapshot()
    if (saved) Object.assign(site, saved, { loaded: true })
  }
  try {
    const early = window.__fansbbsSite
    delete window.__fansbbsSite
    const value = (early && await early) || await api('GET', '/api/v1/site')
    if (mine !== generation || owner !== cacheScope()) return
    allowAnonymousContent(!value.login_required)
    Object.assign(site, value)
    writeSiteSnapshot(value)
  } catch {
    // The defaults are the most permissive reading; the server still has
    // the last word on every request.
  }
  if (mine === generation && owner === cacheScope()) site.loaded = true
}
