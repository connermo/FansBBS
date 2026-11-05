import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fullTime, relativeTime, chatTime, showChatTime, localStamp } from './time.js'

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

const at = (year, month, day, hour, minute) => new Date(year, month - 1, day, hour, minute).toISOString()

describe('chat timestamps', () => {
  it('shows the first message, five-minute gaps and calendar day changes', () => {
    expect(showChatTime(at(2026, 11, 5, 10, 0))).toBe(true)
    expect(showChatTime(at(2026, 11, 5, 10, 4), at(2026, 11, 5, 10, 0))).toBe(false)
    expect(showChatTime(at(2026, 11, 5, 10, 5), at(2026, 11, 5, 10, 0))).toBe(true)
    expect(showChatTime(at(2026, 11, 5, 0, 1), at(2026, 11, 4, 23, 59))).toBe(true)
    expect(showChatTime('invalid')).toBe(false)
  })
  it('formats local dates with enough context for old messages', () => {
    const now = new Date(2026, 10, 5, 12)
    expect(chatTime(at(2026, 11, 5, 9, 3), now)).toBe('09:03')
    expect(chatTime(at(2026, 11, 4, 9, 3), now)).toBe('昨天 09:03')
    expect(chatTime(at(2026, 11, 3, 9, 3), now)).toBe('星期二 09:03')
    expect(chatTime(at(2026, 10, 1, 9, 3), now)).toBe('10月1日 09:03')
    expect(chatTime(at(2025, 10, 1, 9, 3), now)).toBe('2025年10月1日 09:03')
    expect(chatTime('invalid', now)).toBe('')
  })
})

describe('invalid timestamps and local filenames', () => {
  it.each([null, undefined, '', 'invalid'])('does not display an invalid timestamp %s', (value) => {
    expect(fullTime(value)).toBe('')
    expect(relativeTime(value)).toBe('')
    expect(chatTime(value)).toBe('')
    expect(showChatTime(value)).toBe(false)
  })
  it('uses the local calendar and clock for downloads near midnight', () => {
    expect(localStamp(new Date(2026, 10, 5, 0, 3, 8))).toBe('20261105-000308')
  })
})
