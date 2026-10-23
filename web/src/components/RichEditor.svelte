<script>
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
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import LinkIcon from '@lucide/svelte/icons/link'
  import Video from '@lucide/svelte/icons/square-play'
  import Undo from '@lucide/svelte/icons/undo-2'
  import Redo from '@lucide/svelte/icons/redo-2'
  import { onMount, untrack } from 'svelte'
  import { Editor } from '@tiptap/core'
  import StarterKit from '@tiptap/starter-kit'
  import { Markdown } from '@tiptap/markdown'
  import Image from '@tiptap/extension-image'
  import { TableKit } from '@tiptap/extension-table'
  import { TaskList, TaskItem } from '@tiptap/extension-list'
  import { Placeholder } from '@tiptap/extensions'
  import VideoDialog from './VideoDialog.svelte'
  import LinkDialog from './LinkDialog.svelte'
  import { LinkPreviews } from '../lib/editorpreviews.js'

  // onfiles receives images that were pasted or dropped in; onpick opens the
  // file chooser. uploading is how many images are still on their way.
  let { value = $bindable(''), placeholder = '', onfiles, onpick, uploading = 0 } = $props()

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

  const sizes = ['25%', '50%', '75%', '100%']

  function setSize(width) {
    editor.chain().focus().updateAttributes('image', { width }).run()
  }

  const onImage = $derived(tick >= 0 && !!editor && editor.isActive('image'))
  const imageSize = $derived(tick >= 0 && onImage ? (editor.getAttributes('image').width ?? null) : null)

  onMount(() => {
    editor = new Editor({
      element: host,
      extensions: [
        // Markdown has no underline.
        StarterKit.configure({ underline: false, link: { openOnClick: false, protocols: ['http', 'https', 'mailto'] } }),
        SizedImage,
        TableKit.configure({ table: { resizable: false } }),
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
        attributes: { class: 'markdown', role: 'textbox', 'aria-multiline': 'true', 'aria-label': '正文' },
        handlePaste: (_, event) => takeFiles(event, event.clipboardData),
        handleDrop: (_, event) => takeFiles(event, event.dataTransfer),
      },
      onUpdate: ({ editor }) => {
        // An empty last paragraph would otherwise leave blank lines at the end.
        written = editor.isEmpty ? '' : editor.getMarkdown().trimEnd()
        value = written
      },
      onTransaction: () => tick++,
    })
    return () => editor.destroy()
  })

  // A change from outside: another draft, or an edit in the Markdown tab.
  $effect(() => {
    if (value === written || !editor) return
    written = value
    editor.commands.setContent(value, { contentType: 'markdown', emitUpdate: false })
  })

  function takeFiles(event, data) {
    const files = [...(data?.files ?? [])].filter((f) => f.type.startsWith('image/'))
    if (files.length === 0) return false
    event.preventDefault()
    onfiles?.(files)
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

  let choosingVideo = $state(false)
  // Where the cursor goes back to once a dialog has closed: the browser puts
  // focus back on the text, but not the cursor where it was.
  let resume = null

  function openDialog(which) {
    resume = editor.state.selection
    if (which === 'video') choosingVideo = true
    else linking = true
  }

  function resumed() {
    const size = editor.state.doc.content.size
    const at = resume ?? editor.state.selection
    editor.chain().focus().setTextSelection({ from: Math.min(at.from, size), to: Math.min(at.to, size) }).run()
  }

  // Puts a link on a line of its own, which posts show as a card: one that
  // plays a video, or one that shows where the link leads.
  function insertLine(href) {
    const { selection } = editor.state
    const from = selection.$from
    const to = selection.$to
    const line = { type: 'paragraph', content: [{ type: 'text', text: href, marks: [{ type: 'link', attrs: { href } }] }] }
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

  const groups = [
    [
      { label: '加粗', icon: Bold, on: 'bold', act: run('toggleBold') },
      { label: '斜体', icon: Italic, on: 'italic', act: run('toggleItalic') },
      { label: '删除线', icon: Strikethrough, on: 'strike', act: run('toggleStrike') },
      { label: '行内代码', icon: Code, on: 'code', act: run('toggleCode') },
    ],
    [
      { label: '二级标题', icon: Heading2, on: ['heading', { level: 2 }], act: run('toggleHeading', { level: 2 }) },
      { label: '三级标题', icon: Heading3, on: ['heading', { level: 3 }], act: run('toggleHeading', { level: 3 }) },
    ],
    [
      { label: '无序列表', icon: List, on: 'bulletList', act: run('toggleBulletList') },
      { label: '有序列表', icon: ListOrdered, on: 'orderedList', act: run('toggleOrderedList') },
      { label: '任务列表', icon: ListChecks, on: 'taskList', act: run('toggleTaskList') },
      { label: '引用', icon: Quote, on: 'blockquote', act: run('toggleBlockquote') },
      { label: '代码块', icon: CodeBlock, on: 'codeBlock', act: run('toggleCodeBlock') },
    ],
    [
      { label: '链接', icon: LinkIcon, on: 'link', act: openLink },
      { label: '插入图片', icon: ImagePlus, image: true, act: () => onpick?.() },
      { label: '插入视频', icon: Video, act: () => openDialog('video') },
      { label: '表格', icon: Table, on: 'table', act: run('insertTable', { rows: 3, cols: 3, withHeaderRow: true }) },
      { label: '分隔线', icon: Minus, act: run('setHorizontalRule') },
    ],
    [
      { label: '撤销', icon: Undo, can: 'undo', act: run('undo') },
      { label: '重做', icon: Redo, can: 'redo', act: run('redo') },
    ],
  ]

  const active = (item) => tick >= 0 && !!editor && !!item.on && editor.isActive(...[item.on].flat())
  const blocked = (item) => (item.image && uploading > 0) || (tick >= 0 && !!editor && !!item.can && !editor.can()[item.can]())
</script>

<div class="rich">
  <div class="tools" role="toolbar" aria-label="格式">
    {#each groups as group, i (i)}
      {#if i > 0}<span class="sep"></span>{/if}
      {#each group as item (item.label)}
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
    {/each}
    {#if onImage}
      <span class="sep"></span>
      <span class="sizes" role="group" aria-label="图片宽度">
        {#each sizes as size (size)}
          <button type="button" class="text" class:on={imageSize === size} aria-pressed={imageSize === size} title="占正文宽度的 {size}" onmousedown={(event) => event.preventDefault()} onclick={() => setSize(size)}>{size}</button>
        {/each}
        <button type="button" class="text" class:on={imageSize === null} aria-pressed={imageSize === null} title="按图片本身的大小显示" onmousedown={(event) => event.preventDefault()} onclick={() => setSize(null)}>原始</button>
      </span>
    {/if}
    {#if uploading > 0}<span class="busy" role="status">图片上传中…</span>{/if}
  </div>
  <div class="page" bind:this={host}></div>
</div>

<VideoDialog bind:open={choosingVideo} oninsert={insertLine} onclosed={resumed} />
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

  .tools button {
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

  .tools button:hover:not(:disabled) {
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
    font-size: 11px;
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
    font-size: 11px;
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
    color: #b5b3ae;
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

  .page :global(.tiptap table) {
    display: table;
  }

  .page :global(.tiptap td p),
  .page :global(.tiptap th p) {
    margin: 0;
  }

  .page :global(.tiptap .selectedCell) {
    background: var(--accent-soft);
  }

  /* A link on a line of its own shows the card a post will show, with the
     line itself under it, small, to be edited. */
  .page :global(.tiptap [data-editor-preview]) {
    max-width: 640px;
    margin: 1em 0 4px;
    user-select: none;
  }

  .page :global(.tiptap [data-editor-preview] figure[data-video]) {
    margin: 0;
  }

  .page :global(.tiptap [data-editor-preview] [data-video-play]),
  .page :global(.tiptap [data-editor-preview] a[data-card]) {
    cursor: default;
  }

  .page :global(.tiptap p[data-embed-line]) {
    max-width: 640px;
    overflow: hidden;
    color: var(--muted);
    font-size: 12px;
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
