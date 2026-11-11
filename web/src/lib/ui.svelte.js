// State shared by components that are far apart in the tree.
// toastAction, when set, is a button in the toast: { label, run }.
export const ui = $state({ postFitWidth: storedPostFitWidth(), drawer: false, toast: '', toastAction: null, sideCollapsed: storedCollapsed(), sideChosen: storedCollapsed() })

// One reading preference shared by the post, its replies and the editor.
function storedPostFitWidth() {
  try { return localStorage.getItem('fansbbs.post-fit-width') === 'true' } catch { return false }
}
export function togglePostFitWidth() {
  ui.postFitWidth = !ui.postFitWidth
  try { localStorage.setItem('fansbbs.post-fit-width', String(ui.postFitWidth)) } catch { /* Optional preference. */ }
}

// The forum column can shrink to its icons on a wide screen; the choice is
// kept for the next visit, including on administration pages.
export function placeSide() {
  ui.sideCollapsed = ui.sideChosen
}

function storedCollapsed() {
  try {
    return localStorage.getItem('fansbbs.sideCollapsed') === '1'
  } catch {
    return false
  }
}

export function toggleSide() {
  ui.sideChosen = !ui.sideChosen
  placeSide()
  try {
    localStorage.setItem('fansbbs.sideCollapsed', ui.sideChosen ? '1' : '0')
  } catch {
    // It then lasts until the page is closed.
  }
}

// The post editor. post is set when editing; onSaved gets the saved post.
// title is what the title field holds, for the list to show beside it.
// The images being looked at full screen: those of one post or reply, as
// { src, alt, el }, el being the picture in the page it grows out of and
// goes back into, and which is shown.
export const viewer = $state({ images: [], index: 0 })

export function openViewer(images, index = 0) {
  Object.assign(viewer, { images, index })
}

function savedNewDraft() {
  try {
    const draft = JSON.parse(localStorage.getItem('fansbbs.draft'))
    return typeof draft?.title === 'string' && typeof draft.body === 'string' ? draft : null
  } catch { return null }
}
export const composer = $state({ open: false, generation: 0, post: null, onSaved: null, title: '', body: '', persist: null, draft: savedNewDraft() })

export function suspendComposer() {
  if (!composer.open) return
  composer.persist?.()
  composer.open = false
}

export function openComposer(post = null, onSaved = null) {
  if (composer.open && composer.post?.id === post?.id) return
  if (composer.open) composer.persist?.()
  composer.generation++
  composer.post = post
  composer.onSaved = onSaved
  composer.title = post?.title ?? ''
  composer.body = post?.body ?? composer.draft?.body ?? ''
  composer.open = true
}

// The dialog that starts a private conversation, with whom it is to.
export const messaging = $state({ open: false, to: [] })

export function openMessage(to = []) {
  messaging.to = to
  messaging.open = true
}

// Bumped when a conversation changes, so that the inbox loads again.
export const messages = $state({ version: 0 })

export function messagesChanged() {
  messages.version++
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
