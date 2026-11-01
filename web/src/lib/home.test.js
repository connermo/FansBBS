import { beforeEach, expect, it, vi } from 'vitest'
vi.mock('./api.js', () => ({ api: vi.fn() }))
vi.mock('./profile.svelte.js', () => ({ zone: () => 'UTC' }))
const { api } = await import('./api.js')
const { clearFeedCache } = await import('./feed.svelte.js')
const { home, loadHome } = await import('./home.svelte.js')

beforeEach(() => {
  clearFeedCache()
  loadHome(null)
  api.mockReset()
})

function serve() {
  api.mockImplementation(async (_method, path) => path.endsWith('/summary') ? { about: path } : { days: [1] })
}

it('restores the overview immediately and replaces it when the background response arrives', async () => {
  serve()
  loadHome(1)
  await vi.waitFor(() => expect(home.summary?.about).toBe('/api/v1/forums/1/summary'))
  loadHome(2)
  await vi.waitFor(() => expect(home.summary?.about).toBe('/api/v1/forums/2/summary'))
  let finish
  api.mockImplementation((_method, path) => path.endsWith('/summary') ? new Promise((resolve) => finish = resolve) : Promise.resolve({ days: [2] }))
  loadHome(1)
  expect(home.summary.about).toBe('/api/v1/forums/1/summary')
  expect(home.days).toEqual([1])
  finish({ about: 'updated' })
  await vi.waitFor(() => expect(home.summary.about).toBe('updated'))
})

it('keeps cached overviews offline and clears them on permission failures', async () => {
  serve()
  loadHome(1)
  await vi.waitFor(() => expect(home.summary).not.toBeNull())
  api.mockRejectedValue(new Error('offline'))
  loadHome(1)
  await Promise.resolve()
  expect(home.summary).not.toBeNull()
  expect(home.error).toBeNull()
  api.mockRejectedValue(Object.assign(new Error('forbidden'), { status: 403 }))
  loadHome(1)
  await vi.waitFor(() => expect(home.error?.status).toBe(403))
  expect(home.summary).toBeNull()
  expect(home.days).toBeNull()
})

it('does not reuse overviews after the session cache is cleared', async () => {
  serve()
  loadHome(1)
  await vi.waitFor(() => expect(home.summary).not.toBeNull())
  clearFeedCache()
  api.mockImplementation(() => new Promise(() => {}))
  loadHome(1)
  expect(home.summary).toBeNull()
  loadHome(null)
})
