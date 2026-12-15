import { tr } from './i18n.svelte.js'
import { Marked } from 'marked'
import DOMPurify from 'dompurify'
import { embedLinks } from './embeds.js'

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

// Uploaded images the server keeps a smaller copy of: not GIFs, which may
// move. The copy is no larger than this on a side.
const uploadedImage = /^\/media\/[0-9a-f]{64}\.(jpg|jpeg|png|webp)$/
export const previewSide = 1600

// How wide a text is, a wide character (Chinese, say) counting as two.
const shortCell = 16
function textWidth(text) {
  let w = 0
  for (const c of text.trim()) w += /[\u1100-\u115f\u2e80-\ua4cf\uac00-\ud7a3\uf900-\ufaff\ufe30-\ufe4f\uff00-\uff60\uffe0-\uffe6]/.test(c) ? 2 : 1
  return w
}

purify.addHook('afterSanitizeAttributes', (node) => {
  // Video and link cards are the page's own, made after this: a post
  // cannot fake one.
  for (const { name } of [...(node.attributes ?? [])]) {
    if (name === 'data-music' || name.startsWith('data-video') || name.startsWith('data-link') || name.startsWith('data-card') || name === 'data-href' || name === 'data-short' || name === 'data-table-scroll') {
      node.removeAttribute(name)
    }
  }
  if (node.tagName === 'A' && node.hasAttribute('href')) {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer nofollow ugc')
  }
  if (node.tagName === 'IMG') {
    node.setAttribute('loading', 'lazy')
    node.setAttribute('referrerpolicy', 'no-referrer')
    // An uploaded image is shown through its smaller copy; the original
    // stays at hand for the viewer. Only this sets where the original is.
    node.removeAttribute('data-original')
    const src = node.getAttribute('src') ?? ''
    if (uploadedImage.test(src)) {
      node.setAttribute('data-original', src)
      node.setAttribute('src', src + '?w=' + previewSide)
    }
  }
  // Chinese may break between any two characters, so a table would squeeze
  // its short columns to a character or two to give a long one room. A
  // cell short enough stays on one line.
  if ((node.tagName === 'TD' || node.tagName === 'TH') && textWidth(node.textContent) <= shortCell) {
    node.setAttribute('data-short', '')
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
export function renderMarkdownContent(source) {
  return linkMentions(purify.sanitize(marked.parse(source ?? ''), policy))
}

export function renderMarkdown(source) {
  const html = renderMarkdownContent(source)
  return /<table\b|<a [^>]*href="(?:https?:|\/media\/)/i.test(html) ? withBlocks(html) : html
}

// A bare link on a line of its own becomes a card: one that plays a video,
// or one filled in with where it leads (see linkcards.js).
function withBlocks(html) {
  const root = document.createElement('template')
  root.innerHTML = html
  embedLinks(root.content)
  for (const table of root.content.querySelectorAll('table')) {
    const scroll = document.createElement('div')
    scroll.setAttribute('data-table-scroll', '')
    const width = table.getAttribute('width')
    if (['25%', '50%', '75%', '100%'].includes(width)) scroll.setAttribute('width', width)
    scroll.setAttribute('role', 'region')
    scroll.setAttribute('aria-label', tr('表格区域'))
    scroll.tabIndex = 0
    table.before(scroll)
    scroll.append(table)
  }
  return root.innerHTML
}

// @username, as the server finds mentions: not inside a word, an address,
// a path, a link or code. Each links to the user's page within the site.
const mention = /(^|[^A-Za-z0-9_@/.-])@([A-Za-z0-9_-]{3,32})(?![A-Za-z0-9_-])/g

function linkMentions(html) {
  if (!html.includes('@')) return html
  const root = document.createElement('template')
  root.innerHTML = html
  const walker = document.createTreeWalker(root.content, NodeFilter.SHOW_TEXT, {
    acceptNode: (node) => (node.parentElement?.closest('a, code, pre') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  })
  const texts = []
  while (walker.nextNode()) texts.push(walker.currentNode)
  for (const text of texts) {
    const value = text.nodeValue
    if (!mention.test(value)) continue
    mention.lastIndex = 0
    const parts = document.createDocumentFragment()
    let at = 0
    for (const m of value.matchAll(mention)) {
      const start = m.index + m[1].length
      parts.append(value.slice(at, start))
      const a = document.createElement('a')
      a.href = `/u/${m[2]}`
      a.dataset.mention = ''
      a.textContent = `@${m[2]}`
      parts.append(a)
      at = start + 1 + m[2].length
    }
    parts.append(value.slice(at))
    text.replaceWith(parts)
  }
  return root.innerHTML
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
