import { expect, it } from 'vitest'
import { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { Table, TableKit } from '@tiptap/extension-table'
import { Markdown } from '@tiptap/markdown'
import { withBlockWidth } from './blockWidths.js'
import { renderMarkdown } from './markdown.js'

const SizedStarter = StarterKit.extend({
  addExtensions() { return this.parent().map((extension) => extension.name === 'paragraph' ? withBlockWidth(extension) : extension) },
})
function editor(content) {
  return new Editor({ element: document.createElement('div'), extensions: [SizedStarter, TableKit.configure({ table: false }), withBlockWidth(Table).configure({ renderWrapper: true }), Markdown], content, contentType: 'markdown' })
}
it('retains a table proportion and its rich content when saving and reopening', () => {
  const e = editor('<table width="50%"><tr><th>项目</th><th>链接</th></tr><tr><td><strong>加粗</strong></td><td><a href="https://example.com">文档</a></td></tr></table>')
  try {
    expect(e.getJSON().content[0].attrs.width).toBe('50%')
    const saved = e.getMarkdown()
    expect(saved).toContain('width="50%"')
    expect(saved).not.toContain('tableWrapper')
    e.commands.setContent(saved, { contentType: 'markdown' })
    expect(e.getJSON().content[0].attrs.width).toBe('50%')
    const root = document.createElement('div'); root.innerHTML = renderMarkdown(saved)
    expect(root.querySelector('[data-table-scroll] > table').getAttribute('width')).toBe('50%')
    expect(root.querySelector('strong').textContent).toBe('加粗')
    expect(root.querySelector('a').textContent).toBe('文档')
  } finally { e.destroy() }
})
it.each(['https://github.com/langgenius/dify', 'https://www.youtube.com/watch?v=dQw4w9WgXcQ'])('retains a sized link paragraph and transfers its proportion to the preview: %s', (url) => {
  const e = editor(`<p width="75%"><a href="${url}">${url}</a></p>`)
  try {
    const saved = e.getMarkdown()
    e.commands.setContent(saved, { contentType: 'markdown' })
    expect(e.getJSON().content[0].attrs.width).toBe('75%')
    const root = document.createElement('div'); root.innerHTML = renderMarkdown(saved)
    expect(root.querySelector('[data-link-card], figure[data-video]').getAttribute('width')).toBe('75%')
  } finally { e.destroy() }
})
it('keeps ordinary tables as Markdown and ignores unsupported proportions', () => {
  const e = editor('| a | b |\n|---|---|\n| c | d |')
  try {
    expect(e.getMarkdown()).toMatch(/\| a\s+\| b\s+\|/)
    expect(e.getMarkdown()).not.toContain('<table')
    e.commands.setContent('<p width="999%">text</p>', { contentType: 'markdown' })
    expect(e.getJSON().content[0].attrs.width).toBeNull()
  } finally { e.destroy() }
})
