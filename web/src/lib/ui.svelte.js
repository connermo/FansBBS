// State shared by components that are far apart in the tree.

// toastAction, when set, is a button in the toast: { label, run }.
export const ui = $state({ drawer: false, toast: '', toastAction: null })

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

// Shows a message for a few seconds. An action stays a little longer, so
// there is time to reach it.
export function toast(message, action = null) {
  ui.toast = message
  ui.toastAction = action
  clearTimeout(toastTimer)
  toastTimer = setTimeout(
    () => {
      ui.toast = ''
      ui.toastAction = null
    },
    action ? 6000 : 3000,
  )
}

export function dismissToast() {
  clearTimeout(toastTimer)
  ui.toast = ''
  ui.toastAction = null
}
