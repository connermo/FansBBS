// Version validation happens on every open; age bounds retention, not freshness.
// Snapshots also survive reloads in account-scoped browser Cache Storage.
import { readContent, writeContent, removeContent, clearContent } from './contentCache.js'
const entries = new Map()
const maxAge = 24 * 60 * 60_000
const maxEntries = 100
const maxBytes = 20 << 20
let bytes = 0
let revision = 0
const size = (post) => JSON.stringify(post).length * 2
function remove(id) {
  const saved = entries.get(id)
  if (saved) bytes -= saved.bytes
  entries.delete(id)
}
function trim() {
  while (entries.size > maxEntries || bytes > maxBytes) remove(entries.keys().next().value)
}
export const postMemory = {
  get revision() { return revision },
  get(id) {
    const saved = entries.get(id)
    if (!saved) return null
    if (Date.now() - saved.time >= maxAge) { remove(id); return null }
    entries.delete(id)
    entries.set(id, saved)
    return structuredClone(saved.post)
  },
  async restore(id) {
    const cached = this.get(id)
    if (cached) return cached
    const version = revision
    const saved = await readContent('post', String(id), maxAge)
    if (version !== revision || saved?.id !== id || typeof saved.body !== 'string') return null
    this.set(saved)
    return this.get(id)
  },
  set(post) {
    remove(post.id)
    const used = size(post)
    if (used > maxBytes) return
    entries.set(post.id, { post: structuredClone(post), time: Date.now(), bytes: used })
    bytes += used
    trim()
    writeContent('post', String(post.id), post)
  },
  patch(post) {
    const saved = entries.get(post.id)
    if (saved) {
      bytes -= saved.bytes
      Object.assign(saved.post, structuredClone(post))
      saved.bytes = size(saved.post)
      bytes += saved.bytes
      trim()
      if (entries.has(post.id)) writeContent('post', String(post.id), saved.post)
    }
  },
  remove(id) { remove(id); removeContent('post', String(id)) },
  clear() { entries.clear(); bytes = 0; revision++; clearContent() },
}
