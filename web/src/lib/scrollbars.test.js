import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { showWhileScrolling } from './scrollbars.js'

describe('scrollbars', () => {
  let stop
  beforeEach(() => {
    vi.useFakeTimers()
    stop = showWhileScrolling()
  })
  afterEach(() => {
    stop()
    vi.useRealTimers()
  })

  it('marks what scrolls until it has been still for a moment', () => {
    const box = document.createElement('div')
    const other = document.createElement('div')
    document.body.append(box, other)
    box.dispatchEvent(new Event('scroll'))
    expect(box.classList.contains('scrolling')).toBe(true)
    expect(other.classList.contains('scrolling')).toBe(false)
    vi.advanceTimersByTime(500)
    box.dispatchEvent(new Event('scroll'))
    vi.advanceTimersByTime(500)
    expect(box.classList.contains('scrolling')).toBe(true)
    vi.advanceTimersByTime(400)
    expect(box.classList.contains('scrolling')).toBe(false)
  })
})
