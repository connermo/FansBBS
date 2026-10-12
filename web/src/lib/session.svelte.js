import { api, setToken, handleSessionLost } from './api.js'

const storageKey = 'fansbbs.session'

export const session = $state({ user: null })

// The login dialog. `then` is what the visitor was trying to do when asked to
// log in; it runs once they have.
export const authDialog = $state({ open: false, mode: 'login', then: null })

function save(token, user) {
  setToken(token)
  session.user = user
  try {
    localStorage.setItem(storageKey, JSON.stringify({ token, user }))
  } catch {
    // Storage can be unavailable (private mode); the session then lasts
    // until the page is closed.
  }
}

function clear() {
  setToken(null)
  session.user = null
  try {
    localStorage.removeItem(storageKey)
  } catch {
    // See save.
  }
}

handleSessionLost(clear)

export async function restoreSession() {
  let stored
  try {
    stored = JSON.parse(localStorage.getItem(storageKey))
  } catch {
    stored = null
  }
  if (!stored?.token || !stored.user) return
  setToken(stored.token)
  session.user = stored.user
  try {
    // Picks up role or name changes, and drops a session revoked elsewhere.
    const me = await api('GET', '/api/v1/me')
    save(stored.token, me.user)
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

export function openAuth(mode = 'login', then = null) {
  authDialog.mode = mode
  authDialog.then = then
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
  session.user = user
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey))
    if (stored?.token) localStorage.setItem(storageKey, JSON.stringify({ token: stored.token, user }))
  } catch {
    // See save.
  }
}

// Mirrors the server's rule: authors change their own content, moderators and
// administrators anyone's.
export function canModify(authorId) {
  const user = session.user
  return !!user && (user.id === authorId || user.role === 'moderator' || user.role === 'admin')
}
