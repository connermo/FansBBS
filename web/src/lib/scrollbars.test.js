import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { showWhileScrolling } from './scrollbars.js'

// jsdom lays nothing out: a box is given its sizes here.
function box({ height = 200, scrollHeight = 1000, scrollTop = 0 } = {}) {
  const el = document.createElement('div')
  Object.defineProperties(el, {
    clientHeight: { value: height },
    clientWidth: { value: 300 },
    clientTop: { value: 0 },
    clientLeft: { value: 0 },
    scrollHeight: { value: scrollHeight },
    scrollTop: { value: scrollTop, writable: true },
  })
  el.getBoundingClientRect = () => ({ top: 100, left: 50, width: 300, height })
  document.body.append(el)
  return el
}

const bar = () => document.querySelector('.scrollbar')

describe('scrollbars', () => {
  let stop
  beforeEach(() => {
    vi.useFakeTimers()
    document.body.innerHTML = ''
    stop = showWhileScrolling()
  })
  afterEach(() => {
    stop()
    vi.useRealTimers()
  })

  it('draws a bar beside what scrolls, where its content is', () => {
    const el = box({ scrollTop: 400 })
    el.dispatchEvent(new Event('scroll'))
    expect(bar().classList.contains('shown')).toBe(true)
    // Track 198px from y 101; bar 198 * 200 / 1000 = 39.6px long; 400 of 800
    // scrolled puts it half way along the rest.
    expect(parseFloat(bar().style.height)).toBeCloseTo(39.6)
    expect(parseFloat(bar().style.top)).toBeCloseTo(101 + (198 - 39.6) / 2)
    expect(bar().style.left).toBe('339px')
  })

  it('fades once scrolling stops, then goes', () => {
    const el = box()
    el.dispatchEvent(new Event('scroll'))
    vi.advanceTimersByTime(500)
    el.dispatchEvent(new Event('scroll'))
    vi.advanceTimersByTime(500)
    expect(bar().classList.contains('shown')).toBe(true)
    vi.advanceTimersByTime(400)
    expect(bar().classList.contains('shown')).toBe(false)
    vi.advanceTimersByTime(600)
    expect(bar()).toBeNull()
    // And comes back on the next scroll.
    el.dispatchEvent(new Event('scroll'))
    expect(bar().classList.contains('shown')).toBe(true)
  })

  it('keeps a short bar long enough to see, and none for what does not scroll up and down', () => {
    box({ scrollHeight: 100000 }).dispatchEvent(new Event('scroll'))
    expect(bar().style.height).toBe('24px')
    document.body.innerHTML = ''
    box({ scrollHeight: 200 }).dispatchEvent(new Event('scroll'))
    expect(bar()).toBeNull()
  })

  it('stays while the pointer is on it, and follows a drag', () => {
    const el = box()
    el.dispatchEvent(new Event('scroll'))
    const b = bar()
    b.setPointerCapture = vi.fn()
    b.hasPointerCapture = () => true
    b.releasePointerCapture = vi.fn()
    b.dispatchEvent(new PointerEvent('pointerenter'))
    vi.advanceTimersByTime(3000)
    expect(b.classList.contains('shown')).toBe(true)

    // Track 198 - bar 39.6 = 158.4px of travel for 800px of content.
    b.dispatchEvent(new PointerEvent('pointerdown', { button: 0, clientY: 150, pointerId: 1 }))
    b.dispatchEvent(new PointerEvent('pointermove', { clientY: 229.2, pointerId: 1 }))
    expect(el.scrollTop).toBeCloseTo(400)
    // Held, it stays even with the pointer off it.
    b.dispatchEvent(new PointerEvent('pointerleave'))
    vi.advanceTimersByTime(3000)
    expect(b.classList.contains('shown')).toBe(true)
    b.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 }))
    vi.advanceTimersByTime(900)
    expect(b.classList.contains('shown')).toBe(false)
  })

  it('draws inside the dialog it scrolls in', () => {
    const dialog = document.createElement('dialog')
    document.body.append(dialog)
    const el = box()
    dialog.append(el)
    el.dispatchEvent(new Event('scroll'))
    expect(bar().parentElement).toBe(dialog)
  })
})
