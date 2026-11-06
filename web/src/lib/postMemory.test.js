import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { postMemory } from './postMemory.js'
beforeEach(() => { postMemory.clear(); vi.useFakeTimers() })
afterEach(() => vi.useRealTimers())
it('keeps posts for 24 hours without sharing mutable objects', () => {
  postMemory.set({ id: 1, body: '正文' })
  postMemory.get(1).body = 'changed'
  vi.advanceTimersByTime(12 * 60 * 60_000)
  expect(postMemory.get(1).body).toBe('正文')
  vi.advanceTimersByTime(12 * 60 * 60_000)
  expect(postMemory.get(1)).toBeNull()
})
it('evicts least-recently-used posts and clears on session invalidation', () => {
  for (let id = 1; id <= 100; id++) postMemory.set({ id, body: '正文' })
  postMemory.get(1)
  postMemory.set({ id: 101, body: '正文' })
  expect(postMemory.get(2)).toBeNull()
  expect(postMemory.get(1)).not.toBeNull()
  postMemory.clear()
  expect(postMemory.get(1)).toBeNull()
})
it('bounds memory even if a cached post is patched with a large body', () => {
  postMemory.set({ id: 1, body: '正文' })
  postMemory.patch({ id: 1, body: 'x'.repeat(11 << 20) })
  expect(postMemory.get(1)).toBeNull()
})
