// Existing-post edits are separate from the new-post draft and from other accounts.
const memory = new Map()
const key = (owner, post) => `fansbbs.post-draft:${owner}:${post}`

export function readPostDraft(owner, post) {
  if (!owner || !post) return null
  const id = key(owner, post)
  try {
    const value = JSON.parse(localStorage.getItem(id))
    if (typeof value?.title === 'string' && typeof value.body === 'string' && Array.isArray(value.tags)) return value
  } catch { /* Use the session copy when storage is unavailable. */ }
  return memory.get(id) ?? null
}

export function writePostDraft(owner, post, value) {
  if (!owner || !post) return
  const id = key(owner, post)
  const copy = structuredClone(value)
  memory.set(id, copy)
  try { localStorage.setItem(id, JSON.stringify(copy)) } catch { /* Session only. */ }
}

export function removePostDraft(owner, post) {
  const id = key(owner, post)
  memory.delete(id)
  try { localStorage.removeItem(id) } catch { /* Session only. */ }
}
