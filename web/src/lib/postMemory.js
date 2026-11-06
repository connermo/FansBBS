// Version validation happens on every open; age bounds retention, not freshness.
// Memory is scoped to the current session and never persisted by this module.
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
  set(post) {
    remove(post.id)
    const used = size(post)
    if (used > maxBytes) return
    entries.set(post.id, { post: structuredClone(post), time: Date.now(), bytes: used })
    bytes += used
    trim()
  },
  patch(post) {
    const saved = entries.get(post.id)
    if (saved) {
      bytes -= saved.bytes
      Object.assign(saved.post, structuredClone(post))
      saved.bytes = size(saved.post)
      bytes += saved.bytes
      trim()
    }
  },
  remove,
  clear() { entries.clear(); bytes = 0; revision++ },
}
