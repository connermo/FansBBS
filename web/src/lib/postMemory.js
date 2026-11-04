// Post details are shared across list routes, but never persisted to disk.
const entries = new Map()
let revision = 0
export const postMemory = {
  get revision() { return revision },
  get(id) {
    const saved = entries.get(id)
    if (!saved) return null
    if (Date.now() - saved.time > 10 * 60_000) { entries.delete(id); return null }
    entries.delete(id)
    entries.set(id, saved)
    return structuredClone(saved.post)
  },
  set(post) {
    entries.delete(post.id)
    entries.set(post.id, { post: structuredClone(post), time: Date.now() })
    while (entries.size > 40) entries.delete(entries.keys().next().value)
  },
  patch(post) {
    const saved = entries.get(post.id)
    if (saved) Object.assign(saved.post, structuredClone(post))
  },
  remove(id) { entries.delete(id) },
  clear() { entries.clear(); revision++ },
}
