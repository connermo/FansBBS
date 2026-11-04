import { describe, expect, it } from 'vitest'
import { createScrollFollow } from './chatScroll.js'

describe('streaming chat scroll following', () => {
  it('keeps following when a tool result shrinks the content at the bottom', () => {
    const follow = createScrollFollow()
    follow.reset(500)
    const ticket = follow.ticket()
    follow.scrolled(420, 0)
    expect(follow.allows(ticket)).toBe(true)
  })
  it('keeps following when content grows without a reader gesture', () => {
    const follow = createScrollFollow()
    follow.reset(500)
    const ticket = follow.ticket()
    follow.scrolled(500, 300)
    expect(follow.allows(ticket)).toBe(true)
  })

  it('stops even a small upward scroll within the old 120px threshold', () => {
    const follow = createScrollFollow()
    follow.reset(500)
    const ticket = follow.ticket()
    follow.scrolled(490, 10)
    expect(follow.following).toBe(false)
    expect(follow.allows(ticket)).toBe(false)
    follow.scrolled(490, 500)
    expect(follow.following).toBe(false)
  })

  it('cancels queued scrolling before wheel, touch or keyboard input moves the element', () => {
    const follow = createScrollFollow()
    follow.reset(500)
    const ticket = follow.ticket()
    follow.pause(500)
    follow.scrolled(500, 0)
    expect(follow.allows(ticket)).toBe(false)
    expect(follow.following).toBe(false)
  })

  it('resumes only when the reader scrolls down to the bottom', () => {
    const follow = createScrollFollow()
    follow.pause(100)
    follow.scrolled(400, 50)
    expect(follow.following).toBe(false)
    follow.scrolled(450, 0)
    expect(follow.following).toBe(true)
  })

  it('an explicit jump resumes following but never revives an older queued scroll', () => {
    const follow = createScrollFollow()
    const ticket = follow.ticket()
    follow.pause(100)
    follow.reset(100)
    expect(follow.following).toBe(true)
    expect(follow.allows(ticket)).toBe(false)
    expect(follow.allows(follow.ticket())).toBe(true)
  })
})
