// Shows, in the editor, the cards that posts show for links on a line of
// their own: the video card, or the card for where the link leads. The line
// itself stays as text under the card, to be edited; the card is only a view.
import { mountMusic } from './music.js'
import { Extension } from '@tiptap/core'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import { isBare, localMedia, localVideoCard, musicCard, musicTitle, parseVideo, playVideo, videoCard } from './embeds.js'
import { dressVideo, linkCard, linkPreview } from './linkcards.js'

const key = new PluginKey('linkPreviews')

// line is the link a top-level paragraph holds and nothing else, or null.
export function lineLink(node) {
  if (node.type.name !== 'paragraph' || node.childCount !== 1) return null
  const text = node.firstChild
  const mark = text.isText && text.marks.find((m) => m.type.name === 'link')
  const href = mark?.attrs.href ?? ''
  if ((!/^https?:\/\//i.test(href) && !localMedia(href)) || !isBare(text.text, href)) return null
  return href
}

function preview(href, width) {
  const video = parseVideo(href)
  const box = document.createElement('div')
  box.contentEditable = 'false'
  if (width) box.setAttribute('width', width)
  if (localMedia(href)?.video) {
    box.dataset.editorPreview = 'video'
    box.append(localVideoCard(href))
    return box
  }
  const title = musicTitle(href)
  if (title) {
    box.dataset.editorPreview = 'music'
    const card = musicCard(href, title)
    box.destroyMusic = mountMusic(card, true)
    box.append(card)
    return box
  }
  box.dataset.editorPreview = video ? 'video' : 'link'
  if (video) {
    const figure = videoCard(video)
    figure.querySelector('[data-video-play]')?.setAttribute('tabindex', '-1')
    // The video plays here as it will in the post.
    figure.addEventListener('click', (event) => {
      if (event.target.closest('[data-video-play]')) playVideo(figure)
    })
    if (width) figure.setAttribute('width', '100%')
    box.append(figure)
    linkPreview(href).then((item) => item && dressVideo(figure, item))
  } else {
    linkPreview(href).then((item) => {
      if (!item) return
      const card = linkCard(href, item)
      card.tabIndex = -1
      box.replaceChildren(card)
    })
  }
  // A view of the line, not a way out of the editor.
  box.addEventListener('mousedown', (event) => event.preventDefault())
  box.addEventListener('click', (event) => event.preventDefault())
  return box
}

function build(doc) {
  const found = []
  doc.forEach((node, offset) => {
    const href = lineLink(node)
    if (!href) return
    found.push(
      Decoration.widget(offset, () => preview(href, node.attrs.width), {
        key: 'preview:' + href + ':' + (node.attrs.width ?? ''),
        side: -1,
        ignoreSelection: true,
        stopEvent: (event) => !!event.target.closest?.('[data-music], video'),
        destroy: (box) => box.destroyMusic?.(),
      }),
      Decoration.node(offset, offset + node.nodeSize, { 'data-embed-line': '' }),
    )
  })
  return DecorationSet.create(doc, found)
}

export const LinkPreviews = Extension.create({
  name: 'linkPreviews',
  addProseMirrorPlugins() {
    return [
      new Plugin({
        key,
        state: {
          init: (_, state) => build(state.doc),
          apply: (tr, old) => (tr.docChanged ? build(tr.doc) : old),
        },
        props: {
          decorations: (state) => key.getState(state),
        },
      }),
    ]
  },
})
