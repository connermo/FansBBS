import { api } from './api.js'

// Todo labels are independent of the post catalogue.
export const tags = $state({ items: [], groups: [], loaded: false, error: null })

let loading = null

export function loadTags({ again = false } = {}) {
  if (loading && !again) return loading
  loading = api('GET', '/api/v1/todo-labels').then(
    (result) => {
      tags.items = result.items
      tags.groups = result.groups
      tags.loaded = true
      tags.error = null
    },
    (err) => {
      tags.error = err
      loading = null
    },
  )
  return loading
}
