// State shared by components that are far apart in the tree.

export const ui = $state({ drawer: false, toast: '' })

// The post editor. post is set when editing; onSaved gets the saved post.
// title is what the title field holds, for the list to show beside it.
export const composer = $state({ open: false, post: null, onSaved: null, title: '' })

export function openComposer(post = null, onSaved = null) {
  composer.post = post
  composer.onSaved = onSaved
  composer.title = post?.title ?? ''
  composer.open = true
}

// The report dialog. Exactly one of postId and commentId is set.
export const reporting = $state({ open: false, postId: null, commentId: null })

export function openReport(target) {
  reporting.postId = target.postId ?? null
  reporting.commentId = target.commentId ?? null
  reporting.open = true
}

let toastTimer

export function toast(message) {
  ui.toast = message
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (ui.toast = ''), 3000)
}
