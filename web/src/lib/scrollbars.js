// The site draws its own scrollbars. The system's are hidden (app.css), as
// they look and behave differently everywhere: macOS widens them when the
// pointer passes, Windows keeps them in view. Ours is a thin bar that shows
// while something scrolls and fades once it has been still for a moment. It
// floats over the content and takes no room. While the pointer is on it, it
// stays, and it can be dragged; it fades once the pointer leaves.

const linger = 800
const fade = 500
// What the pointer can hit; the bar drawn inside it is thinner (app.css).
const width = 10
const inset = 1
const minLength = 24

// The bar for each element being scrolled.
const bars = new WeakMap()

function geometry(el) {
  const track = el.clientHeight - 2 * inset
  const length = Math.max(minLength, (track * el.clientHeight) / el.scrollHeight)
  return { track, length, range: el.scrollHeight - el.clientHeight }
}

function place(el, bar) {
  const box = el.getBoundingClientRect()
  const { track, length, range } = geometry(el)
  const top = box.top + el.clientTop + inset + (range > 0 ? ((track - length) * el.scrollTop) / range : 0)
  bar.style.top = `${top}px`
  bar.style.left = `${box.left + el.clientLeft + el.clientWidth - width - inset}px`
  bar.style.height = `${length}px`
}

// Fades the bar after a while, unless the pointer is on it or dragging it;
// then it waits for the pointer to leave or let go.
function schedule(el, entry) {
  clearTimeout(entry.timer)
  entry.timer = setTimeout(() => {
    if (entry.held || entry.bar.matches(':hover')) return
    entry.bar.classList.remove('shown')
    entry.timer = setTimeout(() => {
      entry.bar.remove()
      bars.delete(el)
    }, fade)
  }, linger)
}

function create(el) {
  const bar = document.createElement('div')
  bar.className = 'scrollbar'
  bar.setAttribute('aria-hidden', 'true')
  const entry = { bar, timer: 0, held: false }

  bar.addEventListener('pointerenter', () => {
    clearTimeout(entry.timer)
    bar.classList.add('shown')
  })
  bar.addEventListener('pointerleave', () => {
    if (!entry.held) schedule(el, entry)
  })

  // Dragging moves the content as far as the bar is moved along its track.
  let from = 0
  let start = 0
  bar.addEventListener('pointerdown', (event) => {
    if (event.button !== 0) return
    event.preventDefault()
    bar.setPointerCapture(event.pointerId)
    entry.held = true
    bar.classList.add('held')
    from = event.clientY
    start = el.scrollTop
  })
  bar.addEventListener('pointermove', (event) => {
    if (!entry.held) return
    const { track, length, range } = geometry(el)
    if (track > length) el.scrollTop = start + ((event.clientY - from) * range) / (track - length)
  })
  const release = (event) => {
    if (!entry.held) return
    entry.held = false
    bar.classList.remove('held')
    if (bar.hasPointerCapture(event.pointerId)) bar.releasePointerCapture(event.pointerId)
    schedule(el, entry)
  }
  bar.addEventListener('pointerup', release)
  bar.addEventListener('pointercancel', release)

  // In the dialog the element is in, if any: a modal dialog is drawn over
  // everything else on the page.
  ;(el.closest('dialog') ?? document.body).append(bar)
  bars.set(el, entry)
  return entry
}

function show(el) {
  // Only what scrolls up and down; a code block scrolled sideways has no bar.
  if (el.scrollHeight <= el.clientHeight + 1) return
  const entry = bars.get(el) ?? create(el)
  place(el, entry.bar)
  entry.bar.classList.add('shown')
  schedule(el, entry)
}

export function showWhileScrolling(root = document) {
  const onScroll = (event) => {
    const el = event.target === document ? document.scrollingElement : event.target
    if (el instanceof Element) show(el)
  }
  // Scroll events do not bubble; capturing sees every one of them.
  root.addEventListener('scroll', onScroll, { capture: true, passive: true })
  return () => root.removeEventListener('scroll', onScroll, { capture: true })
}
