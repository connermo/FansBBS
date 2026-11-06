// Explicit cache-first snapshots, separate from HTTP's validate-before-use cache.
// Each active account/role has its own bucket; no token is written into it.
const prefix = 'fansbbs-content-v1:'
const sitePrefix = 'fansbbs-site-cache:'
const budget = 20 << 20
const limits = { post: 100, feed: 20, forums: 1 }
let scope = initialScope()
let epoch = 0
let anonymousAllowed = false
let queue = Promise.resolve()
let clearing = Promise.resolve()
const kindEpochs = new Map()
function identity(user) { return user?.id ? `${user.id}:${user.role || 'user'}` : 'anonymous' }
function initialScope() { try { const saved = JSON.parse(localStorage.getItem('fansbbs.session')); return saved?.token ? identity(saved.user) : 'anonymous' } catch { return 'anonymous' } }
export const cacheScope = () => scope
export function setCacheScope(user) { const next = identity(user); if (next !== scope) { scope = next; epoch++; if (next === 'anonymous') anonymousAllowed = false } }
export function allowAnonymousContent(value) { if (anonymousAllowed !== value) { anonymousAllowed = value; if (scope === 'anonymous') epoch++ } }
const path = (kind, key) => new URL(`/.__fansbbs_cache/${kind}/${encodeURIComponent(key)}`, location.origin).href
const enqueue = (task) => { queue = queue.catch(() => {}).then(task).catch(() => {}); return queue }
const storage = () => typeof caches !== 'undefined' ? caches : null
export const contentCacheAvailable = () => !!storage() && (scope !== 'anonymous' || anonymousAllowed)
const stamp = (kind) => kindEpochs.get(`${scope}:${kind}`) || 0

async function readSnapshot(kind, key, maxAge) {
  const owner = scope, version = epoch, kindVersion = stamp(kind)
  try {
    if (!storage()) return null
    await clearing
    const cache = await caches.open(prefix + owner)
    const response = await cache.match(path(kind, key))
    if (!response) return null
    if (Date.now() - Number(response.headers.get('X-Saved-At')) >= maxAge) { await cache.delete(path(kind, key)); return null }
    const value = await response.json()
    return scope === owner && epoch === version && stamp(kind) === kindVersion ? value : null
  } catch { return null }
}
export function readContent(kind, key, maxAge) {
  if (!contentCacheAvailable()) return Promise.resolve(null)
  let timer
  return Promise.race([readSnapshot(kind, key, maxAge), new Promise(resolve => { timer = setTimeout(() => resolve(null), 120) })]).finally(() => clearTimeout(timer))
}
export function writeContent(kind, key, value) {
  const owner = scope, version = epoch, kindVersion = stamp(kind)
  // Snapshot now: a queued write must not observe subsequent state changes.
  let json
  try { json = JSON.stringify(value) } catch { return }
  const bytes = new TextEncoder().encode(json).length
  if (bytes > budget || !contentCacheAvailable()) return
  return enqueue(async () => {
    if (scope !== owner || epoch !== version || stamp(kind) !== kindVersion) return
    const cache = await caches.open(prefix + owner)
    await cache.delete(path(kind, key))
    await cache.put(path(kind, key), new Response(json, { headers: { 'Content-Type': 'application/json', 'X-Saved-At': String(Date.now()), 'X-Cache-Bytes': String(bytes) } }))
    const keys = await cache.keys(), counts = {}
    let total = 0
    for (const request of keys.reverse()) {
      const response = await cache.match(request)
      const type = new URL(request.url).pathname.split('/')[2]
      const used = Number(response?.headers.get('X-Cache-Bytes')) || 0
      counts[type] = (counts[type] || 0) + 1
      if (counts[type] > (limits[type] || 1) || total + used > budget || Date.now() - Number(response?.headers.get('X-Saved-At')) >= 24 * 60 * 60_000) await cache.delete(request)
      else total += used
    }
  })
}
export function removeContent(kind, key) {
  const owner = scope
  return enqueue(async () => { if (storage()) await (await caches.open(prefix + owner)).delete(path(kind, key)) })
}
export function clearContentKind(kind) {
  const owner = scope
  kindEpochs.set(`${owner}:${kind}`, stamp(kind) + 1)
  return enqueue(async () => {
    if (!storage()) return
    const cache = await caches.open(prefix + owner)
    for (const key of await cache.keys()) if (new URL(key.url).pathname.startsWith(`/.__fansbbs_cache/${kind}/`)) await cache.delete(key)
  })
}
export function clearContent() {
  epoch++
  try { for (const key of Object.keys(sessionStorage)) if (key.startsWith(sitePrefix)) sessionStorage.removeItem(key) } catch { /* Refused storage. */ }
  clearing = enqueue(async () => { if (storage()) for (const name of await caches.keys()) if (name.startsWith(prefix)) await caches.delete(name) })
  return clearing
}
// Only signed-in startup may use a cached site snapshot. Anonymous visitors
// still discover the current login gate before any forum content is shown.
export function readSiteSnapshot() {
  if (scope === 'anonymous') return null
  try {
    const saved = JSON.parse(sessionStorage.getItem(sitePrefix + scope))
    return saved && Date.now() - saved.at < 24 * 60 * 60_000 ? saved.value : null
  } catch { return null }
}
export function writeSiteSnapshot(value) {
  if (scope === 'anonymous') return
  try { sessionStorage.setItem(sitePrefix + scope, JSON.stringify({ at: Date.now(), value })) } catch { /* Network startup remains available. */ }
}
