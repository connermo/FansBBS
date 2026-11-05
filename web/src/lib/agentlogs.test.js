import { describe, expect, it } from 'vitest'
import { byDay, costWords, statusTag } from './agentlogs.js'

describe('agent logs', () => {
  it('tags only what did not go as it should', () => {
    expect(statusTag('ok')).toBe(null)
    expect(statusTag('done')).toBe(null)
    expect(statusTag('error')).toEqual({ words: '出错', tone: 'bad' })
    expect(statusTag('declined').words).toBe('未执行')
  })

  it('tells what an answer cost', () => {
    expect(costWords({ prompt_tokens: 1000, completion_tokens: 234, tools: 2, ms: 3400 })).toBe('1.2k tokens · 2 次工具 · 3.4 秒')
    expect(costWords({})).toBe('')
  })

  it('groups entries by day', () => {
    const now = new Date(2026, 9, 28, 12)
    const groups = byDay(
      [{ ts: new Date(2026, 9, 28, 9).toISOString() }, { ts: new Date(2026, 9, 28, 8).toISOString() }, { ts: new Date(2026, 9, 27, 20).toISOString() }, { ts: new Date(2026, 9, 20, 20).toISOString() }],
      now,
    )
    expect(groups.map((g) => [g.label, g.items.length])).toEqual([['今天', 2], ['昨天', 1], ['10 月 20 日', 1]])
  })
})

describe('log calendar boundaries', () => {
  it.each([[2026, 2, 9, 0, 30], [2026, 10, 1, 23, 30]])('groups yesterday by calendar date across DST', (...parts) => {
    const now = new Date(...parts)
    const yesterday = new Date(now)
    yesterday.setDate(yesterday.getDate() - 1)
    yesterday.setHours(20, 0, 0, 0)
    expect(byDay([{ts:yesterday.toISOString()}], now)[0].label).toBe('昨天')
  })
})
