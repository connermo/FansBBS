import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { classicScrollbars, showWhileScrolling } from './scrollbars.js'

describe('scrollbars', () => {
  let stop
  // jsdom lays nothing out; the probe's sizes are set here.
  const room = (px) => {
    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(100)
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(100 - px)
  }
  beforeEach(() => {
    vi.useFakeTimers()
    document.documentElement.className = ''
    room(15)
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
    expect(document.documentElement.classList.contains('classic-scrollbars')).toBe(true)
  })

  it('leaves floating scrollbars to the system', () => {
    stop()
    document.documentElement.className = ''
    room(0)
    expect(classicScrollbars()).toBe(false)
    stop = showWhileScrolling()
    const box = document.createElement('div')
    document.body.append(box)
    box.dispatchEvent(new Event('scroll'))
    expect(box.classList.contains('scrolling')).toBe(false)
    expect(document.documentElement.classList.contains('classic-scrollbars')).toBe(false)
  })
})
