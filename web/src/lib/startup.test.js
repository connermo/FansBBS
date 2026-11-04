import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { expect, it, vi } from 'vitest'
const source = readFileSync(`${process.cwd()}/public/theme.js`, 'utf8')
function start(stored) {
  const fetch = vi.fn(async () => ({ ok: true, json: async () => ({ name: '测试社区' }) }))
  const window = {}
  const document = { documentElement: { dataset: {}, style: {} } }
  runInNewContext(source, { window, document, localStorage: { getItem: (key) => key === 'fansbbs.session' ? stored : 'dark' }, matchMedia: () => ({ matches: false }), fetch, AbortSignal: { timeout: () => null } })
  return { window, document, fetch }
}
it('starts anonymous site discovery before the application and preserves theme setup', async () => {
  const { window, document, fetch } = start(null)
  expect(document.documentElement.dataset.theme).toBe('dark')
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(await window.__fansbbsSite).toEqual({ name: '测试社区' })
})
it('leaves authenticated discovery to the normal API client', () => {
  const { window, fetch } = start(JSON.stringify({ token: 'test-token' }))
  expect(fetch).not.toHaveBeenCalled()
  expect(window.__fansbbsSite).toBeUndefined()
})
