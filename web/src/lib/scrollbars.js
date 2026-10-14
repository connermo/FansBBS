// Scrollbars show only while something scrolls: whatever scrolls is marked
// with the scrolling class, which app.css gives a visible scrollbar, until it
// has been still for a moment.

const linger = 800

const timers = new WeakMap()

export function showWhileScrolling(root = document) {
  const onScroll = (event) => {
    const el = event.target === document ? document.scrollingElement : event.target
    if (!(el instanceof Element)) return
    el.classList.add('scrolling')
    clearTimeout(timers.get(el))
    timers.set(el, setTimeout(() => el.classList.remove('scrolling'), linger))
  }
  // Scroll events do not bubble; capturing sees every one of them.
  root.addEventListener('scroll', onScroll, { capture: true, passive: true })
  return () => root.removeEventListener('scroll', onScroll, { capture: true })
}
