import { describe, it, expect } from 'vitest'
import { chatMarkdown, groupChats, groupToolActivity, toolActivityCounts, readableFile, sizeWords, thoughtWords } from './agentchat.js'

describe('groupChats', () => {
  it('puts chats under the day they were last talked in', () => {
    const now = new Date('2026-10-25T15:00:00')
    const at = (s) => ({ last_message_at: new Date(s).toISOString() })
    const groups = groupChats([at('2026-10-25T09:00:00'), at('2026-10-24T23:00:00'), at('2026-10-20T10:00:00'), at('2026-09-01T10:00:00'), at('2026-08-01T10:00:00')], now)
    expect(groups.map((g) => [g.label, g.chats.length])).toEqual([
      ['今天', 1],
      ['昨天', 1],
      ['最近 7 天', 1],
      ['更早', 2],
    ])
  })
})

describe('readableFile', () => {
  it('takes text and code, not images or archives', () => {
    expect(readableFile({ name: 'a.txt', type: 'text/plain' })).toBe(true)
    expect(readableFile({ name: 'main.go', type: '' })).toBe(true)
    expect(readableFile({ name: 'Makefile', type: '' })).toBe(true)
    expect(readableFile({ name: 'x.json', type: 'application/json' })).toBe(true)
    expect(readableFile({ name: 'a.png', type: 'image/png' })).toBe(false)
    expect(readableFile({ name: 'a.zip', type: 'application/zip' })).toBe(false)
  })
})

describe('words', () => {
  it('says sizes and times briefly', () => {
    expect(sizeWords(900)).toBe('900 B')
    expect(sizeWords(2560)).toBe('2.5 KB')
    expect(sizeWords(200 * 1024)).toBe('200 KB')
    expect(thoughtWords(400)).toBe('1 秒')
    expect(thoughtWords(75000)).toBe('1 分 15 秒')
  })
})

describe('chatMarkdown', () => {
  it('writes the chat out, leaving out tools', () => {
    const md = chatMarkdown({ name: '助手' }, { title: '标题' }, [
      { role: 'user', body: '你好', attachments: [{ name: 'a.txt', text: 'x' }] },
      { role: 'assistant', body: '', tool_calls: [{}] },
      { role: 'tool', body: '{}' },
      { role: 'assistant', body: '**好**' },
    ])
    expect(md).toBe('# 标题\n\n与 助手 的对话\n\n## 我\n\n> 附件：a.txt\n\n你好\n\n## 助手\n\n**好**\n')
  })
})

describe('chat calendar boundaries', () => {
  it.each([[2026, 2, 9, 0, 30], [2026, 10, 1, 23, 30]])('groups yesterday by calendar date across DST', (...parts) => {
    const now = new Date(...parts)
    const yesterday = new Date(now)
    yesterday.setDate(yesterday.getDate() - 1)
    yesterday.setHours(20, 0, 0, 0)
    expect(groupChats([{last_message_at:yesterday.toISOString()}], now)[0].label).toBe('昨天')
  })
})

describe('tool activity', () => {
  const user = (id) => ({ m: { id, role: 'user' } })
  const call = (id, name = 'list_forums') => ({ id, function: { name, arguments: '{}' } })
  const turn = (id, calls, results = {}, pending = [], body = '') => ({ m: { id, role: 'assistant', status: 'done', body }, calls, results, pending })
  it('merges multiple rounds per question while keeping replies and distinct call IDs', () => {
    const one = call('same-id'), two = call('same-id')
    const grouped = groupToolActivity([user(1), turn(2, [one], { 'same-id': { body: '{}' } }), turn(4, [two], { 'same-id': { body: '{}' } }), turn(6, [], {}, [], '最终回答'), user(7), turn(8, [call('next')])])
    expect(grouped.map((t) => t.m.id)).toEqual([1, 2, 6, 7, 8])
    expect(grouped[1].toolGroup.entries.map((e) => e.key)).toEqual(['2:same-id', '4:same-id'])
    expect(grouped[1].toolGroup.userID).toBe(1)
    expect(grouped[4].toolGroup.entries).toHaveLength(1)
    expect(grouped[4].toolGroup.userID).toBe(7)
  })
  it('keeps pending approvals and explanatory text outside the collapsed activity', () => {
    const read = call('read'), write = call('write', 'create_post')
    const grouped = groupToolActivity([user(1), turn(2, [read, write], { read: { body: '{}' } }, [write], '先查资料')])
    expect(grouped[1].m.body).toBe('先查资料')
    expect(grouped[1].pending).toEqual([write])
    expect(grouped[1].toolGroup.entries.map((e) => e.call.id)).toEqual(['read'])
  })
  it('collapses many reasoning rounds into the same process as their tool activity', () => {
    const rounds = Array.from({ length: 12 }, (_, index) => {
      const step = turn(index + 2, index === 0 ? [call('read')] : [])
      step.m.reasoning = `第 ${index + 1} 轮推理`
      return step
    })
    const grouped = groupToolActivity([user(1), ...rounds, turn(20, [], {}, [], '最终答复')])
    expect(grouped.map((step) => step.m.id)).toEqual([1, 2, 20])
    expect(grouped[1].toolGroup.thoughts).toHaveLength(12)
    expect(grouped[1].toolGroup.steps.slice(0, 2).map((step) => step.kind)).toEqual(['thought', 'tool'])
  })
  it('distinguishes active calls, failures, skipped operations and interrupted history', () => {
    const group = { entries: [
      { result: { body: '{ "error": "失败" }' } },
      { result: { body: '{"declined":true}' } },
      { result: { body: 'plain result' } },
      { result: undefined },
    ] }
    expect(toolActivityCounts(group, true)).toEqual({ total: 4, running: 1, failed: 1, declined: 1, unfinished: 0 })
    expect(toolActivityCounts(group, false)).toEqual({ total: 4, running: 0, failed: 1, declined: 1, unfinished: 1 })
  })
})
