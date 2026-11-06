import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { clearContent, clearContentKind, readContent, writeContent, setCacheScope, readSiteSnapshot, writeSiteSnapshot, allowAnonymousContent } from './contentCache.js'

function memoryStorage() {
  const buckets = new Map()
  const url = key => typeof key === 'string' ? key : key.url
  return {
    async open(name) {
      if (!buckets.has(name)) buckets.set(name, new Map())
      const data = buckets.get(name)
      return {
        async match(key) { return data.get(url(key))?.clone() },
        async put(key, response) { data.set(url(key), response.clone()) },
        async delete(key) { return data.delete(url(key)) },
        async keys() { return [...data.keys()].map(url => ({ url })) },
      }
    },
    async keys() { return [...buckets.keys()] },
    async delete(name) { return buckets.delete(name) },
  }
}
beforeEach(async () => {
  vi.stubGlobal('caches', memoryStorage())
  setCacheScope({ id: 1, role: 'user' })
  await clearContent()
})
afterEach(async () => { await clearContent(); vi.unstubAllGlobals(); vi.useRealTimers() })
it('rehydrates serialized content independently of page memory', async () => {
  await writeContent('post', '12', { id: 12, body: '本地正文' })
  expect(await readContent('post', '12', 10000)).toEqual({ id: 12, body: '本地正文' })
})
it('isolates accounts and roles without storing credentials', async () => {
  await writeContent('post', '12', { id: 12, body: '私有正文' })
  setCacheScope({ id: 2, role: 'user' })
  expect(await readContent('post', '12', 10000)).toBeNull()
  setCacheScope({ id: 1, role: 'admin' })
  expect(await readContent('post', '12', 10000)).toBeNull()
  setCacheScope({ id: 1, role: 'user' })
  expect((await readContent('post', '12', 10000)).body).toBe('私有正文')
})
it('discards queued writes when the session cache is cleared', async () => {
  const write = writeContent('post', '12', { id: 12 })
  await clearContent(); await write
  expect(await readContent('post', '12', 10000)).toBeNull()
})
it('invalidates list snapshots without losing cached article bodies', async () => {
  await writeContent('feed', 'all', { items: [12] })
  await writeContent('post', '12', { body: '正文' })
  await clearContentKind('feed')
  expect(await readContent('feed', 'all', 10000)).toBeNull()
  expect((await readContent('post', '12', 10000)).body).toBe('正文')
})
it('expires saved entries and caps how many posts persist', async () => {
  vi.useFakeTimers({ toFake: ['Date'] })
  for (let id = 1; id <= 101; id++) await writeContent('post', String(id), { id })
  expect(await readContent('post', '1', 10000)).toBeNull()
  expect((await readContent('post', '101', 10000)).id).toBe(101)
  vi.setSystemTime(Date.now() + 10001)
  expect(await readContent('post', '101', 10000)).toBeNull()
})
it('restores startup configuration only for the same signed-in identity', () => {
  writeSiteSnapshot({ name: '内部论坛', login_required: true })
  expect(readSiteSnapshot().name).toBe('内部论坛')
  setCacheScope(null)
  expect(readSiteSnapshot()).toBeNull()
})
it('does not read anonymous content before the login gate has been checked', async () => {
  setCacheScope(null)
  allowAnonymousContent(true)
  await writeContent('post', '12', { id: 12 })
  allowAnonymousContent(false)
  expect(await readContent('post', '12', 10000)).toBeNull()
})
