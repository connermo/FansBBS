import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/svelte'
import { flushSync, tick } from 'svelte'
import AgentColumn from './AgentColumn.svelte'
import MessageColumn from './MessageColumn.svelte'
import NotificationColumn from './NotificationColumn.svelte'
import { api } from '../lib/api.js'
import { session } from '../lib/session.svelte.js'
import { agentMemory } from '../lib/agentMemory.js'
vi.mock('../lib/api.js', async original => ({ ...await original(), api: vi.fn() }))
beforeEach(() => {
  vi.useFakeTimers()
  sessionStorage.clear()
  agentMemory.clear()
  session.user = { id: 1, username: 'owner' }
  vi.stubGlobal('IntersectionObserver', class { observe() {} disconnect() {} })
})
afterEach(() => { cleanup(); vi.clearAllTimers(); vi.useRealTimers(); vi.unstubAllGlobals() })
const cases = [['Agent', AgentColumn, '/api/v1/agents'], ['messages', MessageColumn, '/api/v1/messages'], ['notifications', NotificationColumn, '/api/v1/me/notifications']]
for (const [name, Component, endpoint] of cases) {
  function start() {
    let finish
    api.mockReset().mockImplementation((method, path) => {
      if (path === endpoint) return new Promise(resolve => { finish = resolve })
      return Promise.resolve({ enabled: true, public: true, items: [], forums: [], total: 0 })
    })
    render(Component)
    return () => finish({ items: [] })
  }
  it(`${name}: fast requests never show a loading placeholder`, async () => {
    const finish = start()
    vi.advanceTimersByTime(99); flushSync()
    expect(screen.queryByLabelText('加载中')).toBeNull()
    finish(); await tick(); flushSync()
    vi.advanceTimersByTime(100); flushSync()
    expect(screen.queryByLabelText('加载中')).toBeNull()
  })
  it(`${name}: slow requests show after 100ms and clear on completion`, async () => {
    const finish = start()
    vi.advanceTimersByTime(99); flushSync()
    expect(screen.queryByLabelText('加载中')).toBeNull()
    vi.advanceTimersByTime(1); flushSync()
    expect(screen.getByLabelText('加载中')).toBeTruthy()
    finish(); await tick(); flushSync()
    expect(screen.queryByLabelText('加载中')).toBeNull()
  })
}
