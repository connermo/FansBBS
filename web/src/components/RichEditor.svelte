<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The what-you-see editor for a post body. It reads and writes Markdown, so
  // what is stored stays the same as what agents and the API send. Loaded
  // only when the composer opens: it is the largest part of the UI.
  import Bold from '@lucide/svelte/icons/bold'
  import Italic from '@lucide/svelte/icons/italic'
  import Strikethrough from '@lucide/svelte/icons/strikethrough'
  import Code from '@lucide/svelte/icons/code'
  import Heading2 from '@lucide/svelte/icons/heading-2'
  import Heading3 from '@lucide/svelte/icons/heading-3'
  import List from '@lucide/svelte/icons/list'
  import ListOrdered from '@lucide/svelte/icons/list-ordered'
  import ListChecks from '@lucide/svelte/icons/list-checks'
  import Quote from '@lucide/svelte/icons/text-quote'
  import CodeBlock from '@lucide/svelte/icons/square-code'
  import Table from '@lucide/svelte/icons/table'
  import Minus from '@lucide/svelte/icons/minus'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import LinkIcon from '@lucide/svelte/icons/link'
  import Music from '@lucide/svelte/icons/music'
  import MusicDialog from './MusicDialog.svelte'
  import Video from '@lucide/svelte/icons/square-play'
  import Undo from '@lucide/svelte/icons/undo-2'
  import Redo from '@lucide/svelte/icons/redo-2'
  import { closeHistory } from '@tiptap/pm/history'
  import { onMount, untrack } from 'svelte'
  import { Editor } from '@tiptap/core'
  import StarterKit from '@tiptap/starter-kit'
  import { Markdown } from '@tiptap/markdown'
  import Image from '@tiptap/extension-image'
  import { TableKit, Table as TableNode } from '@tiptap/extension-table'
  import { TaskList, TaskItem } from '@tiptap/extension-list'
  import { Placeholder } from '@tiptap/extensions'
  import VideoDialog from './VideoDialog.svelte'
  import LinkDialog from './LinkDialog.svelte'
  import { LinkPreviews, lineLink } from '../lib/editorpreviews.js'
  import { withBlockWidth, blockWidths } from '../lib/blockWidths.js'
  import { localMedia, musicTitle, parseVideo } from '../lib/embeds.js'
  import EmojiPicker from './EmojiPicker.svelte'
  import { loadEmoji, rememberEmoji, search } from '../lib/emoji.js'

  // onfiles receives images that were pasted or dropped in; onpick opens the
  // file chooser. uploading is how many images are still on their way.
  let { value = $bindable(''), placeholder = '', onfiles, onpick, onattach, onattachments, canUpload = false, uploading = 0, onselection } = $props()

  let host
  let editor
  // What the editor last wrote to value. The text is only turned back into
  // Markdown after an edit, so opening a post does not rewrite it.
  let written = untrack(() => value)
  // Bumped on every change, so that the toolbar re-reads the editor.
  let tick = $state(0)

  const quoted = (text) => String(text).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

  // Markdown's own image syntax has no size, so a picture that was given one
  // is written as an <img> tag. The width is a share of the text column, not
  // pixels, so that it holds on any screen.
  const SizedImage = Image.extend({
    renderMarkdown: (node) => {
      const { src, alt, title, width } = node.attrs ?? {}
      if (!width) return title ? `![${alt ?? ''}](${src ?? ''} "${title}")` : `![${alt ?? ''}](${src ?? ''})`
      const attr = (name, value) => (value ? ` ${name}="${quoted(value)}"` : '')
      return `<img src="${quoted(src ?? '')}"${attr('alt', alt)}${attr('title', title)} width="${quoted(width)}">`
    },
  })

  const sizes = blockWidths
  const SizedStarterKit = StarterKit.extend({
    addExtensions() { return this.parent().map((extension) => extension.name === 'paragraph' ? withBlockWidth(extension) : extension) },
  })
  const SizedTable = withBlockWidth(TableNode)
  const selectedBlock = $derived.by(() => {
    tick
    if (!editor) return null
    if (editor.isActive('image')) return { type: 'image', label: tr('图片宽度'), width: editor.getAttributes('image').width ?? null }
    if (editor.isActive('table')) return { type: 'table', label: tr('表格宽度'), width: editor.getAttributes('table').width ?? null }
    const paragraph = editor.state.selection.$from.parent
    const href = lineLink(paragraph)
    return href ? { type: 'paragraph', label: musicTitle(href) ? tr('音乐播放器宽度') : (localMedia(href)?.video || parseVideo(href)) ? tr('视频宽度') : tr('链接卡片宽度'), width: paragraph.attrs.width ?? null } : null
  })

  function setSize(width) {
    if (selectedBlock) editor.chain().focus().updateAttributes(selectedBlock.type, { width }).run()
  }

  onMount(() => {
    editor = new Editor({
      element: host,
      extensions: [
        // Markdown has no underline.
        SizedStarterKit.configure({ underline: false, link: { openOnClick: false, protocols: ['http', 'https', 'mailto'] } }),
        SizedImage,
        TableKit.configure({ table: false }),
        SizedTable.configure({ resizable: false, renderWrapper: true, View: null }),
        TaskList,
        TaskItem.configure({ nested: true }),
        Placeholder.configure({ placeholder }),
        LinkPreviews,
        // The same dialect the site renders posts with.
        Markdown.configure({ markedOptions: { gfm: true, breaks: true } }),
      ],
      content: written,
      contentType: 'markdown',
      editorProps: {
        attributes: { class: 'markdown', role: 'textbox', 'aria-multiline': 'true', 'aria-label': tr('正文') },
        handleKeyDown: (_, event) => suggestKey(event),
        handlePaste: (_, event) => takeFiles(event, event.clipboardData),
        handleDrop: (_, event) => takeFiles(event, event.dataTransfer),
      },
      onUpdate: ({ editor }) => {
        // An empty last paragraph would otherwise leave blank lines at the end.
        written = editor.isEmpty ? '' : editor.getMarkdown().trimEnd()
        value = written
      },
      onSelectionUpdate: () => reportSelection(),
      onTransaction: () => {
        tick++
        findShortcode()
      },
    })
    return () => editor.destroy()
  })

  // A change from outside: another draft, or an edit in the Markdown tab.
  $effect(() => {
    if (value === written || !editor) return
    written = value
    editor.commands.setContent(value, { contentType: 'markdown', emitUpdate: false })
  })

  function reportSelection() {
    if (!onselection || !editor) return
    const { from, to, empty } = editor.state.selection
    if (empty) { if (editor.isFocused) onselection(null); return }
    const fragment = editor.state.doc.slice(from, to).content
    let images = 0
    fragment.descendants((node) => { if (node.type.name === 'image') images++ })
    onselection({ mode: 'rich', from, to, text: editor.markdown.serialize({ type: 'doc', content: fragment.toJSON() }),
      chars: [...fragment.textBetween(0, fragment.size, '')].length, images,
      document: JSON.stringify(editor.state.doc.toJSON()) })
  }

  export function replaceSelection(selection, markdown) {
    if (!editor || JSON.stringify(editor.state.doc.toJSON()) !== selection.document) return false
    editor.view.dispatch(closeHistory(editor.state.tr))
    const result = editor.commands.insertContentAt({ from: selection.from, to: selection.to }, markdown, { contentType: 'markdown' })
    editor.view.dispatch(closeHistory(editor.state.tr))
    return result
  }

  export function wholeDocument() {
    return { mode: 'rich', from: 0, to: editor.state.doc.content.size, document: JSON.stringify(editor.state.doc.toJSON()) }
  }

  export function undoWriting() { return editor?.commands.undo() }

  function takeFiles(event, data) {
    const files = [...(data?.files ?? [])]
    if (files.length === 0) return false
    event.preventDefault()
    onfiles?.(files.filter((f) => f.type.startsWith('image/')))
    onattachments?.(files.filter((f) => !f.type.startsWith('image/')))
    return true
  }

  export function focus() {
    editor.commands.focus('end')
  }

  export function insertImage(src, alt) {
    // After the selection, not over it: a picture that was just put in is
    // itself selected, and the next one would otherwise replace it.
    const at = editor.state.selection.to
    editor.chain().focus().insertContentAt(at, { type: 'image', attrs: { src, alt } }).run()
  }

  // Puts a link to an attached file where the cursor is.
  export function insertFile(href, name) {
    const at = editor.state.selection.to
    editor
      .chain()
      .focus()
      .insertContentAt(at, [{ type: 'text', text: name, marks: [{ type: 'link', attrs: { href } }] }, { type: 'text', text: ' ' }])
      .run()
  }

  let choosingMusic = $state(false)
  let choosingVideo = $state(false)

  // :smile or :笑 just typed offers the emoji it names, to take with Enter or Tab.
  let emoji = null
  let suggest = $state(null)
  // Where Escape put the offer away, so that it stays away for that word.
  let dismissed = -1

  function findShortcode() {
    const { selection } = editor.state
    const from = selection.$from
    if (!selection.empty || from.parent.type.spec.code || editor.isActive('code')) return (suggest = null)
    const before = from.parent.textBetween(Math.max(0, from.parentOffset - 40), from.parentOffset, undefined, '\ufffc')
    const m = /(?:^|[\s(（，。！？、])(:([a-z0-9_+-]{2,30}|[\u4e00-\u9fff]{1,6}))$/i.exec(before)
    if (!m) return (suggest = null)
    const start = selection.from - m[1].length
    if (start === dismissed) return (suggest = null)
    if (!emoji) {
      loadEmoji().then((data) => {
        emoji = data
        if (editor) findShortcode()
      })
      return (suggest = null)
    }
    const items = search(emoji.all, m[2], 8)
    if (!items.length) return (suggest = null)
    const at = editor.view.coordsAtPos(start)
    const below = innerHeight - at.bottom > 300
    suggest = {
      from: start,
      to: selection.from,
      query: m[2].toLowerCase(),
      items,
      active: suggest?.from === start ? Math.min(suggest.active, items.length - 1) : 0,
      left: Math.min(at.left, innerWidth - 268),
      top: below ? at.bottom + 6 : null,
      bottom: below ? null : innerHeight - at.top + 6,
    }
  }

  function takeEmoji(item) {
    rememberEmoji(item.char)
    editor.chain().focus().insertContentAt({ from: suggest.from, to: suggest.to }, item.char).run()
    suggest = null
  }

  function suggestKey(event) {
    if (!suggest) return false
    const n = suggest.items.length
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      suggest.active = (suggest.active + (event.key === 'ArrowDown' ? 1 : n - 1)) % n
    } else if (event.key === 'Enter' || event.key === 'Tab') {
      takeEmoji(suggest.items[suggest.active])
    } else if (event.key === 'Escape') {
      dismissed = suggest.from
      suggest = null
    } else return false
    event.preventDefault()
    return true
  }

  function putEmoji(char) {
    editor.chain().focus().insertContent(char).run()
  }
  // Where the cursor goes back to once a dialog has closed: the browser puts
  // focus back on the text, but not the cursor where it was.
  let resume = null

  function openDialog(which) {
    resume = editor.state.selection
    if (which === 'video') choosingVideo = true
    else if (which === 'music') choosingMusic = true
    else linking = true
  }

  function resumed() {
    const size = editor.state.doc.content.size
    const at = resume ?? editor.state.selection
    editor.chain().focus().setTextSelection({ from: Math.min(at.from, size), to: Math.min(at.to, size) }).run()
  }

  // Puts a link on a line of its own, which posts show as a card: one that
  // plays a video, or one that shows where the link leads.
  export function insertLine(href, label = href) {
    const { selection } = editor.state
    const from = selection.$from
    const to = selection.$to
    const line = { type: 'paragraph', content: [{ type: 'text', text: label, marks: [{ type: 'link', attrs: { href } }] }] }
    // An empty line takes it; otherwise it goes after the block the cursor is in.
    const chain = editor.chain().focus()
    if (selection.empty && from.depth > 0 && from.parent.type.name === 'paragraph' && from.parent.content.size === 0) {
      chain.insertContentAt({ from: from.before(), to: from.after() }, [line, { type: 'paragraph' }])
    } else {
      chain.insertContentAt(to.depth > 0 ? to.after(1) : to.pos, [line, { type: 'paragraph' }])
    }
    chain.run()
    resume = editor.state.selection
  }

  let linking = $state(false)
  // What the link dialog opens with: the link under the cursor, or the text chosen.
  let linkStart = $state({})

  function openLink() {
    if (editor.isActive('link')) {
      editor.chain().extendMarkRange('link').run()
      const { selection, doc } = editor.state
      const href = editor.getAttributes('link').href ?? ''
      const text = doc.textBetween(selection.from, selection.to)
      const alone = selection.$from.parent.type.name === 'paragraph' && selection.$from.parent.textContent.trim() === text.trim()
      linkStart = { href, text: text === href ? '' : text, mode: text === href && alone ? 'card' : 'text', editing: true }
    } else {
      const { selection, doc } = editor.state
      const text = selection.empty ? '' : doc.textBetween(selection.from, selection.to, ' ').trim()
      const pasted = /^(https?|mailto):\S+$/i.test(text)
      linkStart = { href: pasted ? text : '', text: pasted ? '' : text, mode: text && !pasted ? 'text' : 'card', editing: false }
    }
    openDialog('link')
  }

  // A card is the link on a line of its own; words are a link where they are.
  function placeLink({ href, text, mode }) {
    if (mode === 'card') {
      if (!editor.state.selection.empty) editor.chain().focus().deleteSelection().run()
      insertLine(href)
      return
    }
    const { from, to, empty } = editor.state.selection
    const words = { type: 'text', text, marks: [{ type: 'link', attrs: { href } }] }
    editor
      .chain()
      .focus()
      .insertContentAt({ from, to }, empty ? [words, { type: 'text', text: ' ' }] : [words])
      .run()
    resume = editor.state.selection
  }

  function removeLink() {
    editor.chain().focus().extendMarkRange('link').unsetLink().run()
    resume = editor.state.selection
  }

  const run = (name, ...args) => () => editor.chain().focus()[name](...args).run()

  const groups = $derived([
    [
      { label: tr('加粗'), icon: Bold, on: 'bold', act: run('toggleBold') },
      { label: tr('斜体'), icon: Italic, on: 'italic', act: run('toggleItalic') },
      { label: tr('删除线'), icon: Strikethrough, on: 'strike', act: run('toggleStrike') },
      { label: tr('行内代码'), icon: Code, on: 'code', act: run('toggleCode') },
    ],
    [
      { label: tr('二级标题'), icon: Heading2, on: ['heading', { level: 2 }], act: run('toggleHeading', { level: 2 }) },
      { label: tr('三级标题'), icon: Heading3, on: ['heading', { level: 3 }], act: run('toggleHeading', { level: 3 }) },
    ],
    [
      { label: tr('无序列表'), icon: List, on: 'bulletList', act: run('toggleBulletList') },
      { label: tr('有序列表'), icon: ListOrdered, on: 'orderedList', act: run('toggleOrderedList') },
      { label: tr('任务列表'), icon: ListChecks, on: 'taskList', act: run('toggleTaskList') },
      { label: tr('引用'), icon: Quote, on: 'blockquote', act: run('toggleBlockquote') },
      { label: tr('代码块'), icon: CodeBlock, on: 'codeBlock', act: run('toggleCodeBlock') },
    ],
    [
      { label: tr('链接'), icon: LinkIcon, on: 'link', act: openLink },
      { label: tr('插入图片'), icon: ImagePlus, image: true, act: () => onpick?.() },
      { label: tr('添加附件'), icon: Paperclip, attachment: true, act: () => onattach?.() },
      { label: tr('插入音乐'), icon: Music, act: () => openDialog('music') },
      { label: tr('插入视频'), icon: Video, act: () => openDialog('video') },
      { label: tr('表格'), icon: Table, on: 'table', act: run('insertTable', { rows: 3, cols: 3, withHeaderRow: true }) },
      { label: tr('分隔线'), icon: Minus, act: run('setHorizontalRule') },
    ],
    [
      { label: tr('撤销'), icon: Undo, can: 'undo', act: run('undo') },
      { label: tr('重做'), icon: Redo, can: 'redo', act: run('redo') },
    ],
  ])

  const active = (item) => tick >= 0 && !!editor && !!item.on && editor.isActive(...[item.on].flat())
  const blocked = (item) => ((item.image || item.attachment) && uploading > 0) || (tick >= 0 && !!editor && !!item.can && !editor.can()[item.can]())
</script>

<div class="rich">
  <div class="tools" role="toolbar" aria-label={tr('格式')}>
    {#each groups as group, i (i)}
      {#if i > 0}<span class="sep"></span>{/if}
      {#each group.filter((item) => (!item.attachment || onattach) && (!item.image || onpick)) as item (item.label)}
        <button
          type="button"
          class:on={active(item)}
          aria-pressed={item.on ? active(item) : undefined}
          aria-label={item.label}
          title={item.label}
          disabled={blocked(item)}
          onmousedown={(event) => event.preventDefault()}
          onclick={item.act}
        >
          <item.icon size={16} />
        </button>
      {/each}
      {#if i === 3}<EmojiPicker class="tool" onpick={putEmoji} />{/if}
    {/each}
    {#if selectedBlock}
      <span class="sep"></span>
      <span class="sizes" role="group" aria-label={selectedBlock.label}>
        {#each sizes as size (size)}
          <button type="button" class="text" class:on={selectedBlock.width === size} aria-pressed={selectedBlock.width === size} title="{tr('占正文宽度的 {0}', size)}" onmousedown={(event) => event.preventDefault()} onclick={() => setSize(size)}>{size}</button>
        {/each}
        <button type="button" class="text" class:on={selectedBlock.width === null} aria-pressed={selectedBlock.width === null} title={selectedBlock.type === 'image' ? tr('按图片本身的大小显示') : tr('自动适应正文宽度')} onmousedown={(event) => event.preventDefault()} onclick={() => setSize(null)}>{selectedBlock.type === 'image' ? tr('原始') : tr('自动')}</button>
      </span>
    {/if}
    {#if uploading > 0}<span class="busy" role="status">{tr('文件上传中…')}</span>{/if}
  </div>
  <div class="page" bind:this={host}></div>
</div>

{#if suggest}
  <ul class="suggest" role="listbox" aria-label={tr('表情')} style:left="{suggest.left}px" style:top={suggest.top === null ? null : `${suggest.top}px`} style:bottom={suggest.bottom === null ? null : `${suggest.bottom}px`}>
    {#each suggest.items as item, i (item.char)}
      {@const code = item.codes.find((c) => c.startsWith(suggest.query)) ?? item.codes[0]}
      <li role="option" aria-selected={i === suggest.active}>
        <button type="button" class:on={i === suggest.active} onmousedown={(event) => event.preventDefault()} onmouseenter={() => (suggest.active = i)} onclick={() => takeEmoji(item)}>
          <span class="char">{item.char}</span>
          {#if code}<span class="code">:{code}:</span>{/if}
          <span class="name">{item.name}</span>
        </button>
      </li>
    {/each}
    <li class="keys" aria-hidden="true">{tr('↑↓ 选择 · Enter 插入 · Esc 关闭')}</li>
  </ul>
{/if}

<MusicDialog {canUpload} bind:open={choosingMusic} oninsert={insertLine} onclosed={resumed} />
<VideoDialog {canUpload} bind:open={choosingVideo} oninsert={insertLine} onclosed={resumed} />
<LinkDialog bind:open={linking} start={linkStart} oninsert={placeLink} onremove={removeLink} onclosed={resumed} />

<style>
  /* Stays in view while the text scrolls under it. */
  .tools {
    position: sticky;
    z-index: 1;
    top: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    margin: 0 -6px 14px;
    padding: 4px 0;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
  }

  .tools button,
  .tools :global(button.tool) {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .tools button:hover:not(:disabled),
  .tools :global(button.tool:hover) {
    background: var(--tint);
    color: var(--text);
  }

  .sizes {
    display: inline-flex;
    gap: 2px;
  }

  .tools button.text {
    width: auto;
    padding: 0 7px;
    font-size: var(--font-size-caption, 11px);
  }

  .tools button.on {
    background: var(--accent-soft);
    color: var(--accent-strong);
  }

  .tools button:disabled {
    opacity: 0.35;
    cursor: default;
  }

  .busy {
    margin-left: auto;
    padding-right: 6px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .sep {
    width: 1px;
    height: 16px;
    margin: 0 4px;
    background: var(--border);
  }

  .page :global(.tiptap) {
    min-height: 50vh;
    outline: none;
  }

  .page :global(.tiptap p.is-editor-empty:first-child::before) {
    float: left;
    height: 0;
    color: var(--placeholder);
    content: attr(data-placeholder);
    pointer-events: none;
  }

  .page :global(.tiptap li p) {
    margin: 0;
  }

  .page :global(.tiptap ul[data-type='taskList']) {
    padding-left: 0.2em;
    list-style: none;
  }

  .page :global(.tiptap ul[data-type='taskList'] li) {
    display: flex;
    gap: 0.4em;
  }

  .page :global(.tiptap ul[data-type='taskList'] li > div) {
    flex: 1;
    min-width: 0;
  }

  .page :global(.tiptap ul[data-type='taskList'] p) {
    margin: 0;
  }

  .page :global(.tiptap .tableWrapper) {
    max-width: 100%;
    overflow-x: auto;
  }

  .page :global(.tiptap td p),
  .page :global(.tiptap th p) {
    margin: 0;
  }

  .page :global(.tiptap .selectedCell) {
    background: var(--accent-soft);
  }

  .suggest {
    position: fixed;
    z-index: 50;
    width: 260px;
    margin: 0;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 10px 30px rgb(0 0 0 / 16%);
    list-style: none;
  }

  .suggest button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    text-align: left;
    cursor: pointer;
  }

  .suggest button.on {
    background: var(--accent-soft);
  }

  .suggest .char {
    font-size: 18px;
  }

  .suggest .code {
    flex-shrink: 1;
    min-width: 0;
    overflow: hidden;
    font-family: var(--mono);
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .suggest .name {
    flex: none;
    max-width: 45%;
    margin-left: auto;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-body, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .suggest .keys {
    padding: 4px 8px 2px;
    border-top: 1px solid var(--border);
    margin-top: 4px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  /* The emoji button sits with the toolbar's own. */
  .tools :global(button.tool.on) {
    background: var(--accent-soft);
    color: var(--accent-strong);
  }

  /* A link on a line of its own shows the card a post will show, with the
     line itself under it, small, to be edited. */
  .page :global(.tiptap [data-editor-preview]) {
    max-width: var(--post-link-max, 640px);
    transition: max-width var(--post-width-duration, 180ms) ease;
    margin: 1em 0 4px;
    user-select: none;
  }

  .page :global(.tiptap :is([data-editor-preview], p[data-embed-line])[width]) {
    max-width: 100%;
    margin-left: auto;
    margin-right: auto;
  }

  .page :global(.tiptap [data-editor-preview="video"]) {
    margin-left: auto;
    margin-right: auto;
  }

  .page :global(.tiptap [data-editor-preview] figure[data-video]) {
    margin: 0 auto;
  }

  .page :global(.tiptap [data-editor-preview] [data-video-play]),
  .page :global(.tiptap [data-editor-preview] a[data-card]) {
    cursor: default;
  }

  .page :global(.tiptap p[data-embed-line]) {
    max-width: var(--post-link-max, 640px);
    transition: max-width var(--post-width-duration, 180ms) ease;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .page :global(.tiptap p[data-embed-line] a) {
    color: var(--muted);
  }

  .page :global(.tiptap img.ProseMirror-selectednode) {
    outline: 2px solid var(--accent);
  }
</style>
