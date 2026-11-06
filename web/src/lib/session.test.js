import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('./api.js', () => ({ api: vi.fn(), setToken: vi.fn(), handleSessionLost: vi.fn() }))

const { api, setToken, handleSessionLost } = await import('./api.js')
const whenLost = handleSessionLost.mock.calls
const {
  session,
  authDialog,
  restoreSession,
  login,
  logout,
  requireLogin,
  isStaff,
  isAdmin,
  canModify,
  moderatesForum,
  moderatesAny,
  forumAccess,
  updateUser,
  resendVerification,
  changeEmail,
  confirmEmail,
  requestPasswordReset,
  resetPassword,
  changePassword,
} = await import('./session.svelte.js')

const { agentMemory } = await import('./agentMemory.js')

const alice = { id: 1, username: 'alice', role: 'user' }
const stored = () => JSON.parse(localStorage.getItem('fansbbs.session'))

describe('session', () => {
  beforeEach(async () => {
    api.mockReset()
    api.mockResolvedValue(null)
    await logout()
    setToken.mockClear()
    authDialog.open = false
    authDialog.then = null
  })

  it('starts logged out when nothing is stored', async () => {
    await restoreSession()
    expect(session.user).toBeNull()
    expect(api).toHaveBeenCalledTimes(1) // only the logout above
  })

  it('logs in, remembers the session and forgets it on logout', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: alice })
    await login('alice', 'pw')
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/auth/login', { body: { login: 'alice', password: 'pw' } })
    expect(session.user).toEqual(alice)
    expect(setToken).toHaveBeenLastCalledWith('t1')
    expect(stored()).toEqual({ token: 't1', user: alice })

    api.mockRejectedValueOnce(new Error('offline'))
    await logout()
    expect(session.user).toBeNull()
    expect(setToken).toHaveBeenLastCalledWith(null)
    expect(localStorage.getItem('fansbbs.session')).toBeNull()
  })

  it('clears Agent snapshots on account changes and logout', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: alice })
    await login('alice', 'pw')
    agentMemory.putChat(42, { items: [{ body: 'private' }] })
    agentMemory.putList('1|mine|', { items: [{ id: 2 }] })
    agentMemory.putAgent(2, { agent: { id: 2 }, chats: [] })
    api.mockResolvedValueOnce({ token: 't2', user: { id: 2, username: 'bob', role: 'user' } })
    await login('bob', 'pw')
    expect(agentMemory.getChat(42)).toBeNull()
    expect(agentMemory.getList('1|mine|')).toBeNull()
    expect(agentMemory.getAgent(2)).toBeNull()
    agentMemory.putChat(43, { items: [] })
    await logout()
    expect(agentMemory.getChat(43)).toBeNull()
  })

  it('restores a stored session and picks up changes to the user', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: alice }))
    api.mockResolvedValueOnce({ user: { ...alice, role: 'moderator' } })
    await restoreSession()
    expect(setToken).toHaveBeenCalledWith('t1')
    expect(session.user.role).toBe('moderator')
    expect(stored().user.role).toBe('moderator')
  })

  it('does not restore a slow startup response after logout', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: alice }))
    let finish
    api.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const pending = restoreSession()
    await logout()
    finish({ user: alice })
    await pending
    expect(session.user).toBeNull()
    expect(stored()).toBeNull()
  })

  it('does not overwrite a new account with a slow startup response', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: alice }))
    let finish
    api.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const pending = restoreSession()
    const bob = { id: 2, username: 'bob', role: 'user' }
    api.mockResolvedValueOnce({ token: 't2', user: bob })
    await login('bob', 'pw')
    finish({ user: alice })
    await pending
    expect(session.user).toEqual(bob)
    expect(stored().token).toBe('t2')
  })

  it('keeps the stored session while the server cannot be reached', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: alice }))
    api.mockRejectedValueOnce(new Error('offline'))
    await restoreSession()
    expect(session.user).toEqual(alice)
  })

  it('ignores stored data that is not a session', async () => {
    localStorage.setItem('fansbbs.session', '{not json')
    await restoreSession()
    expect(session.user).toBeNull()
  })

  it('drops the session when the server rejects its token', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: alice })
    await login('alice', 'pw')
    whenLost[0][0]()
    expect(session.user).toBeNull()
    expect(localStorage.getItem('fansbbs.session')).toBeNull()
  })

  it('asks a visitor to log in, then carries on with what they were doing', async () => {
    const action = vi.fn()
    requireLogin(action)
    expect(action).not.toHaveBeenCalled()
    expect(authDialog).toMatchObject({ open: true, mode: 'login' })

    api.mockResolvedValueOnce({ token: 't1', user: alice })
    await login('alice', 'pw')
    expect(action).toHaveBeenCalledTimes(1)
    expect(authDialog).toMatchObject({ open: false, then: null })

    requireLogin(action)
    expect(action).toHaveBeenCalledTimes(2)
    expect(authDialog.open).toBe(false)
  })

  it('knows who may change what', async () => {
    expect([canModify(1), isStaff(), isAdmin()]).toEqual([false, false, false])
    for (const [role, own, others, staff, admin] of [
      ['user', true, false, false, false],
      ['moderator', true, true, true, false],
      ['admin', true, true, true, true],
    ]) {
      api.mockResolvedValueOnce({ token: 't', user: { ...alice, role } })
      await login('alice', 'pw')
      expect([canModify(1), canModify(2), isStaff(), isAdmin()]).toEqual([own, others, staff, admin])
    }
  })

  it('knows which forums a moderator named for some of them moderates', async () => {
    const open = { view: ['everyone'], reply: ['users'], post: ['users'], upload: ['users'] }
    const all = { view: true, reply: true, post: true, upload: true }
    const forums = [
      { id: 1, permissions: open, viewer: { ...all, moderator: true } },
      { id: 2, permissions: { ...open, post: [] }, viewer: { ...all, moderator: true } },
      { id: 3, permissions: { view: [], reply: [], post: [], upload: [] }, viewer: { view: true, reply: false, post: false, upload: false, moderator: false } },
    ]
    expect(moderatesAny(forums)).toBe(false)
    // Signed out, whether anyone may stands for what logging in could give.
    expect([1, 2, 3, 99].map((id) => forumAccess(id, forums).post)).toEqual([true, false, false, true])
    expect(forumAccess(3, forums).reply).toBe(false)
    api.mockResolvedValueOnce({ token: 't', user: alice })
    await login('alice', 'pw')
    expect([1, 2, 3].map((id) => moderatesForum(id, forums))).toEqual([true, true, false])
    expect([1, 2, 3].map((id) => forumAccess(id, forums).post)).toEqual([true, true, false])
    expect(moderatesAny(forums)).toBe(true)
    expect(moderatesAny(forums.slice(2))).toBe(false)
  })

  it('learns of an address change waiting to be confirmed', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: alice }))
    api.mockResolvedValueOnce({ user: alice, pending_email: 'new@example.com' })
    await restoreSession()
    expect(session.pendingEmail).toBe('new@example.com')

    api.mockResolvedValueOnce({ user: { ...alice, email: 'a2@example.com' } })
    await changeEmail('a2@example.com', 'pw')
    expect(api).toHaveBeenLastCalledWith('PUT', '/api/v1/me/email', { body: { email: 'a2@example.com', password: 'pw' } })
    expect([session.user.email, session.pendingEmail]).toEqual(['a2@example.com', ''])
    expect(stored().user.email).toBe('a2@example.com')

    await resendVerification()
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/me/email/verification')
  })

  it('confirms an address, and updates the session when it is the visitor\'s own', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: { ...alice, email_verified: false } })
    await login('alice', 'pw')
    session.pendingEmail = 'new@example.com'
    api.mockResolvedValueOnce({ ...alice, email: 'new@example.com', email_verified: true })
    await confirmEmail('secret')
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/auth/verify-email', { body: { token: 'secret' } })
    expect(session.user).toMatchObject({ email: 'new@example.com', email_verified: true })
    expect(session.pendingEmail).toBe('')

    // Someone else's link, opened in this browser, leaves the session alone.
    api.mockResolvedValueOnce({ id: 2, username: 'bob', email_verified: true })
    expect((await confirmEmail('other')).username).toBe('bob')
    expect(session.user.id).toBe(1)
  })

  it('confirms only after the stored session is restored', async () => {
    localStorage.setItem('fansbbs.session', JSON.stringify({ token: 't1', user: { ...alice, email_verified: false } }))
    let answerMe
    api.mockImplementationOnce(() => new Promise((resolve) => (answerMe = resolve)))
    restoreSession()
    api.mockResolvedValueOnce({ ...alice, email_verified: true })
    const confirming = confirmEmail('secret')
    await Promise.resolve()
    expect(api).toHaveBeenCalledTimes(2) // logout in beforeEach, then GET /me
    answerMe({ user: { ...alice, email_verified: false } })
    await confirming
    expect(session.user.email_verified).toBe(true)
  })

  it('picks up the user from another tab of the same session', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: { ...alice, email_verified: false } })
    await login('alice', 'pw')
    const tell = (user) =>
      window.dispatchEvent(new StorageEvent('storage', { key: 'fansbbs.session', newValue: JSON.stringify({ token: 't1', user }) }))
    tell({ ...alice, email_verified: true })
    expect(session.user.email_verified).toBe(true)
    tell({ id: 2, username: 'bob' })
    expect(session.user.id).toBe(1)
  })

  it('asks for, uses and changes passwords', async () => {
    await requestPasswordReset('alice')
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/auth/password-reset', { body: { login: 'alice' } })

    const action = vi.fn()
    requireLogin(action)
    api.mockResolvedValueOnce({ token: 't2', user: alice })
    await resetPassword('secret', 'new password 1')
    expect(api).toHaveBeenLastCalledWith('POST', '/api/v1/auth/password-reset/confirm', { body: { token: 'secret', password: 'new password 1' } })
    // Resetting logs in, like any login: what the visitor was doing goes on.
    expect(session.user).toEqual(alice)
    expect(stored().token).toBe('t2')
    expect(action).toHaveBeenCalledTimes(1)
    expect(authDialog.open).toBe(false)

    await changePassword('new password 1', 'new password 2')
    expect(api).toHaveBeenLastCalledWith('PUT', '/api/v1/me/password', { body: { current_password: 'new password 1', new_password: 'new password 2' } })
  })

  it('keeps the token when the profile changes', async () => {
    api.mockResolvedValueOnce({ token: 't1', user: alice })
    await login('alice', 'pw')
    updateUser({ ...alice, display_name: '爱丽丝' })
    expect(session.user.display_name).toBe('爱丽丝')
    expect(stored()).toEqual({ token: 't1', user: { ...alice, display_name: '爱丽丝' } })
  })
})
