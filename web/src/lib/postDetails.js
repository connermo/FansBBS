import { api } from './api.js'

// Revalidate mutable state separately from the versioned Markdown. A cached
// article does not need downloading again just because somebody replied/liked.
export async function revalidatePost(id, cached) {
  if (cached?.id === id && cached.updated_at) {
    let state
    try { state = await api('GET', `/api/v1/posts/${id}/state`) }
    catch (error) {
      // A rolling deployment may briefly route to an older API instance.
      // Full GET still checks visibility if the article really was removed.
      if (error.status !== 404) throw error
    }
    if (state?.id === id && state.updated_at === cached.updated_at) {
      return { ...state, body: cached.body, preview_image: cached.preview_image ?? '' }
    }
  }
  return api('GET', `/api/v1/posts/${id}`)
}
