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
    // Track 196px from y 102; bar 196 * 200 / 1000 = 39.2px long; 400 of 800
    // scrolled puts it half way along the rest.
    expect(parseFloat(bar().style.height)).toBeCloseTo(39.2)
    expect(parseFloat(bar().style.top)).toBeCloseTo(102 + (196 - 39.2) / 2)
    expect(bar().style.left).toBe('342px')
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

  it('draws inside the dialog it scrolls in', () => {
    const dialog = document.createElement('dialog')
    document.body.append(dialog)
    const el = box()
    dialog.append(el)
    el.dispatchEvent(new Event('scroll'))
    expect(bar().parentElement).toBe(dialog)
  })
})
