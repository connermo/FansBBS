import { Marked } from 'marked'
import DOMPurify from 'dompurify'

const escapes = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }
const escape = (s) => s.replace(/[&<>"]/g, (c) => escapes[c])

const marked = new Marked({
  gfm: true,
  breaks: true,
  renderer: {
    // The language travels in a data attribute: class is stripped from user
    // content below, so that a post cannot borrow the site's own styles.
    code({ text, lang }) {
      const name = (lang ?? '').trim().split(/\s+/)[0].toLowerCase()
      const attr = /^[a-z0-9+#-]{1,24}$/.test(name) ? ` data-lang="${name}"` : ''
      return `<pre><code${attr}>${escape(text)}</code></pre>\n`
    },
  },
})

const purify = DOMPurify(window)

purify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A' && node.hasAttribute('href')) {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer nofollow ugc')
  }
  if (node.tagName === 'IMG') {
    node.setAttribute('loading', 'lazy')
    node.setAttribute('referrerpolicy', 'no-referrer')
  }
  // Task list items are the only inputs Markdown produces.
  if (node.tagName === 'INPUT') {
    if (node.getAttribute('type') === 'checkbox') node.setAttribute('disabled', '')
    else node.remove()
  }
})

const policy = {
  USE_PROFILES: { html: true },
  FORBID_TAGS: ['style', 'form', 'button', 'select', 'textarea', 'dialog', 'iframe', 'video', 'audio'],
  FORBID_ATTR: ['style', 'class', 'id', 'name', 'srcset'],
}

// Posts and comments are untrusted: the Markdown is rendered, then everything
// that could run script or restyle the page is removed.
export function renderMarkdown(source) {
  return purify.sanitize(marked.parse(source ?? ''), policy)
}

let highlighter

// Colours fenced code blocks that name a known language. The highlighter is
// loaded the first time a page actually has one.
export async function highlightCode(root) {
  const blocks = root.querySelectorAll('pre > code[data-lang]:not([data-highlighted])')
  if (blocks.length === 0) return
  highlighter ??= import('./highlight.js')
  const { default: hljs } = await highlighter
  for (const block of blocks) {
    if (!block.isConnected || !hljs.getLanguage(block.dataset.lang)) continue
    block.innerHTML = hljs.highlight(block.textContent, { language: block.dataset.lang }).value
    block.dataset.highlighted = ''
  }
}
