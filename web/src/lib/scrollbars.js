// The site draws its own scrollbars. The system's are hidden (app.css), as
// they look and behave differently everywhere: macOS widens them when the
// pointer passes, Windows keeps them in view. Ours is a thin bar that shows
// while something scrolls and fades once it has been still for a moment. It
// floats over the content and takes no room. It is not draggable; wheels,
// trackpads and keys scroll as before.

const linger = 800
const fade = 500
const width = 6
const inset = 2
const minLength = 24

// The bar for each element being scrolled, and its timer.
const bars = new WeakMap()

function place(el, bar) {
  const box = el.getBoundingClientRect()
  const track = el.clientHeight - 2 * inset
  const length = Math.max(minLength, (track * el.clientHeight) / el.scrollHeight)
  const range = el.scrollHeight - el.clientHeight
  const top = box.top + el.clientTop + inset + (range > 0 ? ((track - length) * el.scrollTop) / range : 0)
  bar.style.top = `${top}px`
  bar.style.left = `${box.left + el.clientLeft + el.clientWidth - width - inset}px`
  bar.style.height = `${length}px`
}

function show(el) {
  // Only what scrolls up and down; a code block scrolled sideways has no bar.
  if (el.scrollHeight <= el.clientHeight + 1) return
  let entry = bars.get(el)
  if (!entry) {
    const bar = document.createElement('div')
    bar.className = 'scrollbar'
    bar.setAttribute('aria-hidden', 'true')
    // In the dialog the element is in, if any: a modal dialog is drawn
    // over everything else on the page.
    ;(el.closest('dialog') ?? document.body).append(bar)
    entry = { bar, timer: 0 }
    bars.set(el, entry)
  }
  place(el, entry.bar)
  entry.bar.classList.add('shown')
  clearTimeout(entry.timer)
  entry.timer = setTimeout(() => {
    entry.bar.classList.remove('shown')
    entry.timer = setTimeout(() => {
      entry.bar.remove()
      bars.delete(el)
    }, fade)
  }, linger)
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
