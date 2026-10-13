import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fullTime, relativeTime } from './time.js'

describe('time', () => {
  const now = new Date(2026, 9, 13, 10, 30, 0)
  const ago = (seconds) => new Date(now.getTime() - seconds * 1000).toISOString()

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(now)
  })
  afterEach(() => vi.useRealTimers())

  it('writes a full time in local time, zero padded', () => {
    expect(fullTime(new Date(2026, 0, 5, 9, 7).toISOString())).toBe('2026-01-05 09:07')
  })

  it.each([
    [0, '刚刚'],
    [59, '刚刚'],
    [60, '1 分钟前'],
    [3599, '59 分钟前'],
    [3600, '1 小时前'],
    [86399, '23 小时前'],
    [86400, '1 天前'],
    [86400 * 29, '29 天前'],
  ])('%i seconds ago reads as %s', (seconds, text) => {
    expect(relativeTime(ago(seconds))).toBe(text)
  })

  it('falls back to the date after a month', () => {
    expect(relativeTime(ago(86400 * 30))).toBe('2026-09-13')
  })
})
