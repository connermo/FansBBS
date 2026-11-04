// Track the reader's intent independently of the growing response height.
// A ticket prevents a queued render from overriding a newer scroll gesture.
export const chatBottomMargin = 8

export function createScrollFollow() {
  let following = true
  let lastTop = 0
  let epoch = 0
  return {
    get following() { return following },
    reset(top = 0) {
      following = true
      lastTop = top
      epoch++
    },
    pause(top = lastTop) {
      following = false
      lastTop = top
      epoch++
    },
    scrolled(top, remaining) {
      // Collapsing content can clamp scrollTop upward while still at the bottom.
      if (top < lastTop - 0.5 && remaining > chatBottomMargin) this.pause(top)
      else if (!following && top > lastTop + 0.5 && remaining <= chatBottomMargin) this.reset(top)
      lastTop = top
      return following
    },
    ticket() { return epoch },
    allows(ticket) { return following && ticket === epoch },
  }
}
