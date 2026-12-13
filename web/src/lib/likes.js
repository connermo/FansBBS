import { api } from './api.js'
import { session } from './session.svelte.js'
import { toast } from './ui.svelte.js'

const pending = new Map()

// Serialize writes per item. While a request is in flight, only the latest
// intent matters. Always calculate the preview from the last confirmed count.
export async function toggleItemLike(kind, item, changed = () => {}) {
  const user = session.user?.id
  if (!user) return
  const path = `/api/v1/${kind}/${item.id}/like`
  const key = `${user}:${path}`
  const active = pending.get(key)
  const state = active ?? { liked: !!item.viewer?.liked, count: item.like_count ?? 0 }
  state.wanted = !(active ? state.wanted : state.liked)
  state.render = (settled) => {
    const liked = settled ? state.liked : state.wanted
    item.viewer = { ...item.viewer, liked }
    item.like_count = Math.max(0, state.count + Number(liked) - Number(state.liked))
    changed(item, settled)
  }
  state.render(false)
  if (active) return
  pending.set(key, state)
  try {
    while (state.wanted !== state.liked) {
      const sent = state.wanted
      const result = await api(sent ? 'PUT' : 'DELETE', path)
      if (session.user?.id !== user) return
      state.liked = result.liked
      state.count = result.like_count
      if (sent === state.wanted) break
      if (state.liked !== state.wanted) state.render(false)
    }
  } catch (error) {
    if (session.user?.id === user) toast(error.message)
  } finally {
    pending.delete(key)
    if (session.user?.id === user) state.render(true)
  }
}
