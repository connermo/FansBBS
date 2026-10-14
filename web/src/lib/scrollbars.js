// Scrollbars show only while something scrolls: whatever scrolls is marked
// with the scrolling class, which app.css gives a visible scrollbar, until it
// has been still for a moment.
//
// Systems whose own scrollbars already do this, floating over the content
// (macOS, phones), are left alone: styling them on top of their own fading
// makes them jump in width. app.css styles scrollbars only under
// html.classic-scrollbars.

const linger = 800

const timers = new WeakMap()

// Whether the system's scrollbars take room beside the content, as on
// Windows and Linux, rather than float over it.
export function classicScrollbars() {
  const probe = document.createElement('div')
  probe.style.cssText = 'position:absolute;top:-999px;width:100px;height:100px;overflow:scroll;scrollbar-width:auto;scrollbar-color:auto'
  document.body.append(probe)
  const room = probe.offsetWidth - probe.clientWidth
  probe.remove()
  return room > 0
}

export function showWhileScrolling(root = document) {
  if (!classicScrollbars()) return () => {}
  document.documentElement.classList.add('classic-scrollbars')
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
