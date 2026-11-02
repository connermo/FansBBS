import { afterEach, describe, expect, it, vi } from 'vitest'
import { createAgentMemory } from './agentMemory.js'

afterEach(() => vi.useRealTimers())

describe('shared Agent page cache', () => {
  it('retains snapshots across readers without sharing mutable objects', () => {
    const memory = createAgentMemory()
    memory.putChat(1, { items: [{ id: 11, body: 'saved' }] })
    memory.getChat(1).items[0].body = 'changed'
    expect(memory.getChat(1).items[0].body).toBe('saved')
    memory.putAgent(2, { agent: { id: 2 }, chats: [{ id: 1 }] })
    expect(memory.getAgent(2).chats).toEqual([{ id: 1 }])
  })

  it('bounds recently used chats and expires old snapshots', () => {
    vi.useFakeTimers()
    const memory = createAgentMemory(2, 1000)
    memory.putChat(1, { items: [] })
    memory.putChat(2, { items: [] })
    memory.getChat(1)
    memory.putChat(3, { items: [] })
    expect(memory.getChat(2)).toBeNull()
    expect(memory.getChat(1)).not.toBeNull()
    vi.advanceTimersByTime(1000)
    expect(memory.getChat(1)).toBeNull()
  })

  it('keeps list tabs separate and restores independent snapshots', () => {
    const memory = createAgentMemory()
    memory.putList('1|mine|', { items: [{ id: 2 }], scrollTop: 120 })
    memory.putList('1|public|search', { items: [{ id: 3 }], scrollTop: 0 })
    const first = memory.getList('1|mine|')
    first.items.push({ id: 99 })
    expect(memory.getList('1|mine|')).toEqual({ items: [{ id: 2 }], scrollTop: 120 })
    expect(memory.getList('1|public|search').items).toEqual([{ id: 3 }])
  })

  it('clears both private messages and Agent metadata', () => {
    const memory = createAgentMemory()
    memory.putChat(1, { items: [] })
    memory.putAgent(2, { agent: { id: 2 }, chats: [] })
    memory.putList('user:1|mine', { items: [{ id: 2 }], scrollTop: 120 })
    memory.clear()
    expect(memory.getChat(1)).toBeNull()
    expect(memory.getAgent(2)).toBeNull()
    expect(memory.getList('user:1|mine')).toBeNull()
  })
})
