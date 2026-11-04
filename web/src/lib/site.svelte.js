import { api } from './api.js'

// How the site is set up, as far as the UI needs to know. Loaded once at
// start; the defaults hold until then.
export const site = $state({ registration: 'open', mail: false, loaded: false })

export async function loadSite() {
  try {
    const early = window.__fansbbsSite
    delete window.__fansbbsSite
    Object.assign(site, (early && await early) || await api('GET', '/api/v1/site'))
  } catch {
    // The defaults are the most permissive reading; the server still has
    // the last word on every request.
  }
  site.loaded = true
}
