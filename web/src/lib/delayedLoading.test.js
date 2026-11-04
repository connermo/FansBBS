import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { render, cleanup, screen } from '@testing-library/svelte'
import { flushSync } from 'svelte'
import Harness from './fixtures/DelayedLoading.svelte'
beforeEach(() => vi.useFakeTimers())
afterEach(() => { cleanup(); vi.useRealTimers() })
const advance = (ms) => { vi.advanceTimersByTime(ms); flushSync() }
it('never shows a placeholder when loading completes inside 100ms', async () => {
  const view = render(Harness, { pending: true })
  advance(99)
  expect(screen.queryByRole('status')).toBeNull()
  await view.rerender({ pending: false })
  advance(200)
  expect(screen.queryByRole('status')).toBeNull()
})
it('shows after 100ms and removes immediately when data arrives', async () => {
  const view = render(Harness, { pending: true })
  advance(99)
  expect(screen.queryByRole('status')).toBeNull()
  advance(1)
  expect(screen.getByRole('status').textContent).toBe('加载中')
  await view.rerender({ pending: false })
  expect(screen.queryByRole('status')).toBeNull()
})
it('restarts the delay for a different request and cancels on unmount', async () => {
  const view = render(Harness, { pending: true, requestKey: 1 })
  advance(90)
  await view.rerender({ pending: true, requestKey: 2 })
  advance(99)
  expect(screen.queryByRole('status')).toBeNull()
  advance(1)
  expect(screen.getByRole('status')).toBeTruthy()
  view.unmount()
  expect(vi.getTimerCount()).toBe(0)
})
