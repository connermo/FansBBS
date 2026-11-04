import { render, cleanup, waitFor } from '@testing-library/svelte'
import { flushSync } from 'svelte'
import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { site } from './site.svelte.js'
import { api } from './api.js'
import { session } from './session.svelte.js'
import { loadForums, loadUnread, loadWatches } from './feed.svelte.js'

vi.mock('./feed.svelte.js', async (original) => ({
  ...await original(), loadForums: vi.fn(), loadUnread: vi.fn(), loadWatches: vi.fn(),
}))
vi.mock('./api.js', async (original) => ({
  ...await original(), api: vi.fn(async () => ({ name: 'Private test', login_required: true, registration: 'invite' })),
}))
beforeEach(() => {
  localStorage.clear()
  session.user = null
  Object.assign(site, { loaded: false, login_required: false })
  vi.clearAllMocks()
  window.matchMedia = vi.fn(() => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
})
afterEach(cleanup)
it('waits for site discovery and never loads forums for a private anonymous landing page', async () => {
  render(App)
  expect(loadForums).not.toHaveBeenCalled()
  await waitFor(() => expect(site.loaded).toBe(true))
  expect(loadForums).not.toHaveBeenCalled()
  expect(loadUnread).not.toHaveBeenCalled()
  expect(loadWatches).not.toHaveBeenCalled()
  expect(api).toHaveBeenCalledTimes(1)
})
it('loads forums when a private visitor signs in', async () => {
  const mounted = render(App)
  await waitFor(() => expect(site.loaded).toBe(true))
  flushSync(() => { session.user = { id: 123, email_verified: true } })
  expect(loadForums).toHaveBeenCalledTimes(1)
  expect(loadUnread).toHaveBeenCalledTimes(1)
  mounted.unmount()
})
it('still loads forums for a public anonymous site', async () => {
  const mounted = render(App)
  await waitFor(() => expect(site.loaded).toBe(true))
  flushSync(() => { site.login_required = false })
  expect(loadForums).toHaveBeenCalledTimes(1)
  mounted.unmount()
})
