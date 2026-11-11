import { renderMarkdownContent } from './markdown.js'

export const blockWidths = ['25%', '50%', '75%', '100%']
export const validBlockWidth = (value) => blockWidths.includes(value) ? value : null

// Ordinary blocks retain Markdown syntax. Sized blocks use HTML, like sized
// images, because Markdown has no way to retain their layout across edits.
export function withBlockWidth(extension) {
  return extension.extend({
    addAttributes() {
      return {
        ...this.parent?.(),
        width: {
          default: null,
          parseHTML: (element) => validBlockWidth(element.getAttribute('width')),
          renderHTML: (attrs) => validBlockWidth(attrs.width) ? { width: attrs.width } : {},
        },
      }
    },
    renderHTML(props) {
      const spec = this.parent(props)
      const width = validBlockWidth(props.node.attrs.width)
      if (extension.name === 'table' && width && spec[0] === 'div') spec[1] = { ...spec[1], width }
      return spec
    },
    renderMarkdown(node, helpers) {
      const markdown = this.parent(node, helpers)
      const width = validBlockWidth(node.attrs?.width)
      if (!width) return markdown
      const root = document.createElement('template')
      root.innerHTML = renderMarkdownContent(markdown)
      const element = root.content.querySelector(extension.name === 'table' ? 'table' : 'p')
      if (!element) return markdown
      element.setAttribute('width', width)
      return element.outerHTML
    },
  })
}
