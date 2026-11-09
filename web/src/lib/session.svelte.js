import { setCacheScope } from './contentCache.js'
import { todoListMemory } from './todos.svelte.js'
import { postMemory } from './postMemory.js'
import { api, setToken, handleSessionLost } from './api.js'
import { forums, clearFeedCache } from './feed.svelte.js'
import { forgetLinkPreviews } from './linkcards.js'
import { clearAgentMemory } from './agentMemory.js'

const storageKey = 'fansbbs.session'
let sessionRevision = 0

// pendingEmail is an address the user is changing to and has not confirmed.
export const session = $state({ user: null, pendingEmail: '' })

// The login dialog. `then` is what the visitor was trying to do when asked to
// log in; it runs once they have. invite is the code from an invite link.
export const authDialog = $state({ open: false, mode: 'login', then: null, invite: '' })

function save(token, user) {
  sessionRevision++
  if (session.user?.id !== user.id || session.user?.role !== user.role) {
    clearFeedCache()
    clearAgentMemory()
    todoListMemory.clear()
    postMemory.clear()
  }
  setCacheScope(user)
  setToken(token)
  forgetLinkPreviews()
  session.user = user
  try {
    localStorage.setItem(storageKey, JSON.stringify({ token, user }))
  } catch {
    // Storage can be unavailable (private mode); the session then lasts
    // until the page is closed.
  }
}

function clear() {
  sessionRevision++
  clearFeedCache()
  clearAgentMemory()
  todoListMemory.clear()
  postMemory.clear()
  setCacheScope(null)
  setToken(null)
  forgetLinkPreviews()
  session.user = null
  session.pendingEmail = ''
  try {
    localStorage.removeItem(storageKey)
  } catch {
    // See save.
  }
}

handleSessionLost(clear)

// Another tab changed the user, as when a confirmation link was opened in
// one. Only for the same session: logging in and out stays per tab.
window.addEventListener('storage', (event) => {
  if (event.key !== storageKey || !session.user) return
  try {
    const stored = JSON.parse(event.newValue)
    if (stored?.user?.id === session.user.id) {
      if (stored.user.role !== session.user.role) { clearFeedCache(); clearAgentMemory(); todoListMemory.clear(); postMemory.clear() }
      sessionRevision++
      setCacheScope(stored.user)
      session.user = stored.user
    }
  } catch {
    // Not a session.
  }
})

// The session being restored at start-up, so that what changes the user can
// wait for it rather than be overwritten by it.
let restoring = Promise.resolve()

export function restoreSession() {
  restoring = restore()
  return restoring
}

async function restore() {
  let stored
  try {
    stored = JSON.parse(localStorage.getItem(storageKey))
  } catch {
    stored = null
  }
  if (!stored?.token || !stored.user) return
  const revision = sessionRevision
  setCacheScope(stored.user)
  setToken(stored.token)
  session.user = stored.user
  try {
    // Picks up role or name changes, and drops a session revoked elsewhere.
    const me = await api('GET', '/api/v1/me')
    if (revision !== sessionRevision) return
    save(stored.token, me.user)
    session.pendingEmail = me.pending_email ?? ''
  } catch {
    // A rejected token has been cleared by handleSessionLost; anything else
    // (offline, server down) keeps the stored session.
  }
}

function started(result) {
  save(result.token, result.user)
  const then = authDialog.then
  authDialog.open = false
  authDialog.then = null
  then?.()
}

export async function login(login, password) {
  started(await api('POST', '/api/v1/auth/login', { body: { login, password } }))
}

// Mails a link that sets a new password. The answer is the same whether or
// not the account exists.
export async function requestPasswordReset(login) {
  await api('POST', '/api/v1/auth/password-reset', { body: { login } })
}

// Opens the link from the mail: sets the password and logs in.
export async function resetPassword(token, password) {
  started(await api('POST', '/api/v1/auth/password-reset/confirm', { body: { token, password } }))
}

export async function changePassword(currentPassword, newPassword) {
  await api('PUT', '/api/v1/me/password', { body: { current_password: currentPassword, new_password: newPassword } })
}

export async function register(fields) {
  started(await api('POST', '/api/v1/auth/register', { body: fields }))
}

export async function logout() {
  try {
    await api('POST', '/api/v1/auth/logout')
  } catch {
    // The token is forgotten locally either way.
  }
  clear()
}

// Ends every login session, this one too. Agent tokens keep working.
export async function logoutEverywhere() {
  const { revoked } = await api('POST', '/api/v1/auth/logout-all')
  clear()
  return revoked
}

// Closes the visitor's own account; they are logged out with it.
export async function closeAccount(password) {
  await api('POST', '/api/v1/me/close', { body: { password } })
  clear()
}

export function openAuth(mode = 'login', then = null, invite = '') {
  authDialog.mode = mode
  authDialog.then = then
  authDialog.invite = invite
  authDialog.open = true
}

// Runs action now if logged in, otherwise after the visitor logs in.
export function requireLogin(action) {
  if (session.user) action()
  else openAuth('login', action)
}

export function isStaff() {
  return session.user?.role === 'moderator' || session.user?.role === 'admin'
}

export function isAdmin() {
  return session.user?.role === 'admin'
}

// After the visitor changes their own profile.
export function updateUser(user) {
  sessionRevision++
  if (session.user?.id !== user.id || session.user?.role !== user.role) {
    clearFeedCache()
    clearAgentMemory()
    todoListMemory.clear()
    postMemory.clear()
  }
  setCacheScope(user)
  session.user = user
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey))
    if (stored?.token) localStorage.setItem(storageKey, JSON.stringify({ token: stored.token, user }))
  } catch {
    // See save.
  }
}

export async function changeUsername(username, password) {
  updateUser(await api('PUT', '/api/v1/me/username', { body: { username, password } }))
}

// Mails the link that confirms the address again.
export async function resendVerification() {
  await api('POST', '/api/v1/me/email/verification')
}

export async function changeEmail(email, password) {
  const result = await api('PUT', '/api/v1/me/email', { body: { email, password } })
  updateUser(result.user)
  session.pendingEmail = result.pending_email ?? ''
}

// Opens a link from a mail. It works logged in or not, in any browser; when
// it confirms the visitor's own address the session learns of it at once.
export async function confirmEmail(token) {
  await restoring
  const user = await api('POST', '/api/v1/auth/verify-email', { body: { token } })
  if (session.user?.id === user.id) {
    updateUser(user)
    session.pendingEmail = ''
  }
  return user
}

// Staff moderate every forum; others, as the server says in each forum's
// viewer, the forums they are named for and those forums' sub-forums.
export function moderatesForum(forumId, list = forums.items) {
  if (!session.user) return false
  return isStaff() || !!list.find((f) => f.id === forumId)?.viewer?.moderator
}

// What the visitor may do in a forum: { view, reply, post, upload }.
// Someone not signed in is told what signing in could give, that is
// whether anyone at all may do it, so that replying leads them to log in.
// An unknown forum is left to the server.
export function forumAccess(forumId, list = forums.items) {
  const forum = list.find((f) => f.id === forumId)
  if (!forum) return { view: true, reply: true, post: true, upload: true }
  if (!session.user) {
    const p = forum.permissions
    return { view: true, reply: p.reply.length > 0, post: p.post.length > 0, upload: p.upload.length > 0 }
  }
  return forum.viewer
}

// Whether the visitor moderates any forum at all.
export function moderatesAny(list = forums.items) {
  return isStaff() || list.some((f) => moderatesForum(f.id, list))
}

// Authors change their own content, moderators anything in their forums.
export function canModify(authorId, forumId) {
  const user = session.user
  return !!user && (user.id === authorId || moderatesForum(forumId))
}

// What a post's state leaves open to the visitor, as the server enforces it:
// moderators are held to none of it.
export function canReply(post) {
  if (moderatesForum(post.forum_id)) return true
  return forumAccess(post.forum_id).reply && !post.closed && !post.archived
}

export function canChangePost(post) {
  return canModify(post.author.id, post.forum_id) && (moderatesForum(post.forum_id) || (!post.locked && !post.archived))
}

// Comments on an archived post are frozen with it.
export function canChangeComment(comment, post) {
  return canModify(comment.author.id, post.forum_id) && (moderatesForum(post.forum_id) || !post.archived)
}
