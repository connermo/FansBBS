<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Tabs from './Tabs.svelte'
  import PostWidthToggle from './PostWidthToggle.svelte'
  // When the editor was opened: how long the writing took goes with a new post.
  const openedAt = Date.now()
  // Writing a new post or editing one, in the reading pane's place. The list
  // beside it shows the title as it is typed.
  import WritingAssistant from './WritingAssistant.svelte'
  import BotMessageSquare from '@lucide/svelte/icons/bot-message-square'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import Select from './Select.svelte'
  import Dialog from './Dialog.svelte'
  import X from '@lucide/svelte/icons/x'
  import { onDestroy, untrack, tick } from 'svelte'
  import { api, uploadImage, uploadFile } from '../lib/api.js'
  import { mediaKind, uploadMedia } from '../lib/mediaUpload.js'
  import { site } from '../lib/site.svelte.js'
  import { forums, postAdded, postChanged } from '../lib/feed.svelte.js'
  import { route, navigate, postHref } from '../lib/router.svelte.js'
  import { composer, toast } from '../lib/ui.svelte.js'
  import { tags, loadTags } from '../lib/tags.svelte.js'
  import { forumTree, forumLabel } from '../lib/forums.js'
  import { session, forumAccess } from '../lib/session.svelte.js'
  import { readPostDraft, writePostDraft, removePostDraft } from '../lib/postDrafts.js'
  import { randomId } from '../lib/browser.js'
  import EmojiPicker from './EmojiPicker.svelte'
  import { insertAtCaret } from '../lib/emoji.js'

  loadTags()
  const maxTags = 5
  // The tags not on the post yet, to add from.
  const tagOptions = $derived(
    tags.items.filter((t) => !form.tags.some((n) => n.toLowerCase() === t.name.toLowerCase())).map((t) => ({ value: t.name, label: '#' + t.name })),
  )

  const draftKey = 'fansbbs.draft'
  // The forums the visitor may publish in.
  const postable = () => forums.items.filter((f) => forumAccess(f.id).post)

  const blank = () => ({ forumId: null, title: '', body: '', tags: [], key: randomId(), writingId: randomId(), writingChats: {} })

  function storedDraft() {
    try {
      const saved = JSON.parse(localStorage.getItem(draftKey))
      if (typeof saved?.title === 'string' && typeof saved.body === 'string') {
        const restored = { ...blank(), ...saved, tags: Array.isArray(saved.tags) ? saved.tags : [] }
        // Older drafts did not record which article owned their conversation.
        // Keep the article, but only resume chats explicitly bound to its identity.
        if (!saved.writingId || saved.writingChatOwner !== saved.writingId) restored.writingChats = {}
        return restored
      }
    } catch {
      // No usable draft.
    }
    return blank()
  }

  // An unfinished new post is kept in the browser, so it survives closing
  // the dialog or the page; it is cleared once published.
  function openedDraft() {
    const saved = storedDraft()
    if ((!saved.title && !saved.body) || !postable().some((f) => f.id === saved.forumId)) {
      saved.forumId = postable().find((f) => f.id === route.forumId)?.id ?? postable()[0]?.id ?? null
    }
    return saved
  }

  // This component is made anew each time the editor opens, so what is being
  // edited does not change under it.
  const post = composer.post
  const draftOwner = session.user?.id
  let writingOpen = $state(false)
  let editorWidth = $state(0)
  let hasWritingAgent = $state(false)
  let writingSelection = $state(null)
  let writingSnapshot = null
  let undoBody = null
  let undoMode = null
  function selectedWriting(selection) {
    writingSelection = selection ? { ...selection, source: form.body } : null
  }
  function selectMarkdown() {
    if (!bodyBox || document.activeElement !== bodyBox) return
    const from = bodyBox.selectionStart, to = bodyBox.selectionEnd
    if (from === to) { writingSelection = null; return }
    const text = form.body.slice(from, to)
    const images = (text.match(/!\[[^\]]*\]\([^)]*\)|<img\b[^>]*>/g) ?? []).length
    const plain = text.replace(/!\[[^\]]*\]\([^)]*\)|<img\b[^>]*>/g, '')
    selectedWriting({ mode: 'markdown', from, to, text, chars: [...plain].length, images })
  }
  $effect(() => {
    if (writingSelection && writingSelection.source !== form.body) writingSelection = null
  })

  async function fillWritingDraft(fields) {
    if (busy || uploading || writingSnapshot === null || writingSnapshot !== draftSignature(form)) {
      toast(tr('草稿已变化，未自动覆盖；请让 Agent 根据当前草稿重新生成'))
      return
    }
    if ((fields.title != null && (typeof fields.title !== 'string' || fields.title.length > 200)) ||
      (fields.body != null && (typeof fields.body !== 'string' || fields.body.length > 100000)) ||
      (fields.tags != null && (!Array.isArray(fields.tags) || fields.tags.length > maxTags || fields.tags.some((t) => typeof t !== 'string')))) {
      toast(tr('Agent 返回的标题、正文或标签不符合编辑器要求'))
      return
    }
    if (fields.body != null) {
      const selection = mode === 'rich' ? rich?.wholeDocument() : { mode, from: 0, to: form.body.length }
      if (!selection || !await applyWriting(fields.body, { ...selection, source: form.body }, true)) return
    }
    if (fields.title != null) form.title = fields.title
    if (fields.tags != null) form.tags = fields.tags
    writingSnapshot = draftSignature(form)
    toast(tr('已填入编辑器，检查后可点击发布'))
  }

  async function applyWriting(body, selection, whole = false) {
    if (busy || uploading || !selection || selection.source !== form.body || selection.mode !== mode) {
      toast(tr('原文已变化，未自动修改；请重新选择内容后发送'))
      return
    }
    if ((whole ? 0 : form.body.length - (selection.mode === 'markdown' ? selection.to - selection.from : selection.text?.length ?? 0)) + body.length > 100000) { toast(tr('修改后可能超过正文长度上限，请缩短回复')); return }
    const focused = document.activeElement
    let applied = false
    if (mode === 'rich') applied = rich?.replaceSelection(selection, body)
    else if (bodyBox) {
      const wasOpen = writingOpen
      // Native textarea undo requires a visible, focused editor, including
      // on phones where the chat temporarily takes the editor's place.
      if (!bodyBox.getClientRects().length) { writingOpen = false; await tick() }
      if (selection.source !== form.body || selection.mode !== mode) {
        writingOpen = wasOpen
        toast(tr('原文已变化，未自动修改；请重新选择内容后发送'))
        return
      }
      bodyBox.focus()
      bodyBox.setSelectionRange(selection.from, selection.to)
      // Native text insertion keeps this replacement in the textarea's undo history.
      applied = document.execCommand('insertText', false, body)
      if (applied) form.body = bodyBox.value
      writingOpen = wasOpen
      await tick()
      focused?.focus({ preventScroll: true })
    }
    if (!applied) { toast(tr('未能自动修改，原文已保留')); return }
    writingSelection = null
    undoBody = form.body
    undoMode = mode
    if (!whole) toast(tr('已修改选中内容，可按 ⌘z / Ctrl+z 撤销'))
    return true
  }

  async function undoWritingChange(event) {
    if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey || event.key.toLowerCase() !== 'z') return
    // While the empty chat input still has focus, undo the just-applied article edit.
    // Once the author starts typing, the focused field keeps its own undo behavior.
    if (!undoBody || form.body !== undoBody || mode !== undoMode || event.target.value || !event.target.closest?.('aside[data-writing-assistant]')) return
    event.preventDefault()
    if (mode === 'rich') rich?.undoWriting()
    else {
      const focused = document.activeElement
      const wasOpen = writingOpen
      if (!bodyBox?.getClientRects().length) { writingOpen = false; await tick() }
      bodyBox?.focus()
      document.execCommand('undo')
      form.body = bodyBox.value
      writingOpen = wasOpen
      await tick()
      focused?.focus({ preventScroll: true })
    }
    undoBody = null
  }
  let draft = $state(openedDraft())
  const draftSignature = (value) => JSON.stringify([value.forumId, value.title, value.body, value.tags])
  const initialDraft = untrack(() => draftSignature(draft))
  let closingDraft = $state(false)
  // The forums may still be loading for someone who just logged in: once
  // they are there, a draft without a forum gets one.
  $effect(() => {
    if (draft.forumId !== null || post) return
    const choice = postable().find((f) => f.id === route.forumId) ?? postable()[0]
    if (choice) draft.forumId = choice.id
  })
  let saveTimer
  // Not state: it is read while the component is being taken down, where
  // state still shows its earlier value.
  let published = false
  let discarded = false

  function saveDraft() {
    clearTimeout(saveTimer)
    if (post) {
      if (published || discarded || !dirty) removePostDraft(draftOwner, post.id)
      else writePostDraft(draftOwner, post.id, { title: editing.title, body: editing.body, tags: [...editing.tags], base: post.updated_at })
      return
    }
    try {
      if (!published && !discarded && (draft.title || draft.body || draft.tags.length || Object.values(draft.writingChats ?? {}).some(Boolean))) {
        composer.draft = { title: draft.title, body: draft.body }
        localStorage.setItem(draftKey, JSON.stringify({ forumId: draft.forumId, title: draft.title, body: draft.body, tags: draft.tags, key: draft.key, writingId: draft.writingId, writingChatOwner: draft.writingId, writingChats: draft.writingChats }))
      } else {
        composer.draft = null
        localStorage.removeItem(draftKey)
      }
    } catch {
      // The draft then lasts until the page is closed.
    }
  }

  $effect(() => {
    draft.forumId, draft.title, draft.body, draft.tags.length, draft.key, JSON.stringify(draft.writingChats)
    editing.title, editing.body, JSON.stringify(editing.tags)
    clearTimeout(saveTimer)
    saveTimer = setTimeout(saveDraft, 500)
  })

  // Closing the editor keeps what was typed in the last moment, and clears
  // the stored draft once it has been published.
  $effect(() => {
    composer.persist = saveDraft
    return () => { if (composer.persist === saveDraft) composer.persist = null }
  })
  onDestroy(saveDraft)
  function openedEdit() {
    const saved = post && readPostDraft(draftOwner, post.id)
    if (saved) {
      if (saved.base !== post.updated_at) toast(tr('已恢复本机修改草稿；线上帖子有更新，保存前请核对'))
      return { title: saved.title, body: saved.body, tags: [...saved.tags] }
    }
    return { title: post?.title ?? '', body: post?.body ?? '', tags: [...(post?.tags ?? [])] }
  }
  let editing = $state(openedEdit())

  const modeKey = 'fansbbs.editor'

  function storedMode() {
    try {
      return localStorage.getItem(modeKey) === 'markdown' ? 'markdown' : 'rich'
    } catch {
      return 'rich'
    }
  }

  // 'rich' edits the post as it will look, 'markdown' edits the source.
  let mode = $state(storedMode())
  // The rich editor is fetched the first time it is shown.
  let richModule = $state()
  let rich = $state()

  function setMode(next) {
    writingSelection = null
    mode = next
    try {
      localStorage.setItem(modeKey, next)
    } catch {
      // The choice then lasts until the page is closed.
    }
  }

  $effect(() => {
    if (mode === 'rich') richModule ??= import('./RichEditor.svelte')
  })
  let busy = $state(false)
  let error = $state('')

  const form = $derived(post ? editing : draft)

  $effect(() => {
    composer.title = form.title
    composer.body = form.body
  })

  const dirty = $derived(!!post && (editing.title !== post.title || editing.body !== post.body || editing.tags.join() !== (post.tags ?? []).join()))

  function discardDraft() {
    if (post || busy || uploading > 0) return
    closingDraft = false
    discarded = true
    saveDraft()
    composer.title = ''
    composer.body = ''
    composer.open = false
    toast(tr('草稿已丢弃'))
  }

  function keepDraft() {
    closingDraft = false
    saveDraft()
    composer.open = false
  }

  function close() {
    if (busy || uploading > 0) return
    if (!post && draftSignature(draft) !== initialDraft) {
      closingDraft = true
      return
    }
    if (dirty) {
      if (!window.confirm(tr('放弃对这篇帖子的修改？'))) return
      discarded = true
      saveDraft()
    }
    composer.open = false
  }

  let titleBox = $state()

  // The title grows with its text instead of scrolling.
  $effect(() => {
    form.title
    if (!titleBox) return
    titleBox.style.height = 'auto'
    titleBox.style.height = titleBox.scrollHeight + 'px'
  })

  $effect(() => {
    if (!post) untrack(() => titleBox?.focus())
  })

  function titleKey(event) {
    if (event.key !== 'Enter' || event.isComposing) return
    event.preventDefault()
    if (mode === 'rich') rich?.focus()
    else bodyBox?.focus()
  }

  let bodyBox = $state()
  let picker = $state()
  let uploading = $state(0)
  // Whether files of one's own may go into the forum written in.
  const canUpload = $derived(forumAccess(post ? post.forum_id : draft.forumId).upload)
  const noUploads = $derived(tr('这个版块不能上传图片和附件'))

  // Uploads the images and puts each where the cursor is. A placeholder holds
  // the place meanwhile, so that typing on does not move it.
  async function insertImages(files) {
    const images = [...files].filter((f) => f.type.startsWith('image/'))
    if (images.length === 0) return
    if (!canUpload) {
      error = noUploads
      return
    }
    error = ''
    for (const file of images) {
      const alt = file.name.replace(/\.[^.]*$/, '').replace(/[\[\]]/g, '')
      if (mode === 'rich') {
        uploading++
        try {
          const saved = await uploadImage(file)
          rich?.insertImage(saved.path, alt)
        } catch (err) {
          error = err.message
        } finally {
          uploading--
        }
        continue
      }
      const mark = `![${tr('上传中 {0}…',randomId().slice(0, 8))}]()`
      const at = bodyBox?.selectionStart ?? form.body.length
      const before = form.body.slice(0, at)
      const lead = before && !before.endsWith('\n') ? '\n' : ''
      form.body = before + lead + mark + '\n' + form.body.slice(bodyBox?.selectionEnd ?? at)
      await tick()
      const cursor = (before + lead + mark).length + 1
      bodyBox?.setSelectionRange(cursor, cursor)
      uploading++
      try {
        const saved = await uploadImage(file)
        form.body = form.body.replace(mark, `![${alt}](${saved.path})`)
      } catch (err) {
        form.body = form.body.replace(mark + '\n', '').replace(mark, '')
        error = err.message
      } finally {
        uploading--
      }
    }
  }

  let filePicker = $state()
  let transfers = $state([])
  onDestroy(() => transfers.forEach((item) => item.controller.abort()))

  async function attachMedia(file) {
    const controller = new AbortController()
    const item = $state({ controller, name: file.name, progress: 0 })
    transfers.push(item)
    try {
      const { href, label } = await uploadMedia(file, { signal: controller.signal, progress: (n) => (item.progress = n) })
      if (mode === 'rich') rich?.insertLine(href, label)
      else insertAtCaret(bodyBox, `\n\n[${label}](${href})\n\n`)
    } catch (err) {
      if (!controller.signal.aborted) throw err
    } finally {
      transfers = transfers.filter((transfer) => transfer.controller !== controller)
    }
  }


  // Attaches files other than images, as links where the cursor is.
  async function attachFiles(files) {
    if (!files.length) return
    if (!canUpload) {
      error = noUploads
      return
    }
    error = ''
    for (const file of files) {
      const name = file.name.replace(/[\[\]]/g, '')
      uploading++
      try {
        if (mediaKind(file)) {
          await attachMedia(file)
          continue
        }
        const saved = await uploadFile(file, site.limits?.direct_upload_bytes ?? 0)
        if (mode === 'rich') rich?.insertFile(saved.path, name)
        else {
          const at = bodyBox?.selectionStart ?? form.body.length
          form.body = form.body.slice(0, at) + `[${name}](${saved.path})` + form.body.slice(bodyBox?.selectionEnd ?? at)
        }
      } catch (err) {
        error = err.status === 415 ? tr('「{0}」这类文件不能上传', file.name) : err.message
      } finally {
        uploading--
      }
    }
  }

  function pasted(event) {
    const files = [...(event.clipboardData?.files ?? [])].filter((f) => f.type.startsWith('image/'))
    if (files.length === 0) return
    event.preventDefault()
    insertImages(files)
  }

  function dropped(event) {
    const all = [...(event.dataTransfer?.files ?? [])]
    if (all.length === 0) return
    event.preventDefault()
    insertImages(all.filter((f) => f.type.startsWith('image/')))
    attachFiles(all.filter((f) => !f.type.startsWith('image/')))
  }

  async function submit(event) {
    event.preventDefault()
    if (busy || uploading || !form.title.trim() || !form.body.trim()) return
    busy = true
    error = ''
    try {
      const fields = { title: form.title.trim(), body: form.body, tags: form.tags }
      if (post) {
        const saved = await api('PATCH', `/api/v1/posts/${post.id}`, { body: fields })
        published = true
        saveDraft()
        postChanged(saved)
        composer.onSaved?.(saved)
        composer.open = false
        toast(tr('已保存'))
      } else {
        // The key makes a retry after a lost response return the same post.
        const create = () =>
          api('POST', '/api/v1/posts', { body: { forum_id: draft.forumId, ...fields, compose_seconds: Math.max(0, Math.round((Date.now() - openedAt) / 1000)) }, idempotencyKey: draft.key })
        let saved = await create()
        // A key that was already used returns the post it made back then.
        // That is not this text, so this is sent again as a new post.
        if (saved.title !== fields.title || saved.body !== fields.body) {
          draft.key = randomId()
          saved = await create()
        }
        published = true
        draft.writingChats = {}
        saveDraft()
        postAdded(saved)
        composer.open = false
        if (saved.pending) toast(tr('已提交，等待版主审核后公开'))
        // Stay on the current list if the new post shows up in it.
        const listed = route.page === 'forum' && (route.kind === 'all' || (route.kind === 'forum' && route.forumId === saved.forum_id))
        navigate(listed ? postHref(saved.id) : `/f/${saved.forum_id}/p/${saved.id}`)
      }
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<svelte:window onkeydown={undoWritingChange} onpagehide={saveDraft} />

<section class="pane editor" bind:clientWidth={editorWidth} aria-label={post ? tr('编辑帖子') : tr('发帖')}>
  <div class="writing-layout" class:writing-open={writingOpen && hasWritingAgent}>
  <form onsubmit={submit}>
    <div class="bar">
      <div class="bar-start">
      <button class="icon-btn" type="button" aria-label={tr('取消')} title={post ? tr('取消编辑') : tr('关闭发帖')} disabled={busy || uploading > 0} onclick={close}><X size={20} /></button>
      </div>
      <div class="modes"><Tabs label={tr('编辑方式')} value={mode} onchange={setMode} items={[{value:'rich',label:tr('所见即所得')},{value:'markdown',label:'Markdown'}]} /></div>
      <input
        type="file"
        multiple
        hidden
        aria-label={tr('选择附件')}
        bind:this={filePicker}
        onchange={(event) => {
          attachFiles([...event.currentTarget.files])
          event.currentTarget.value = ''
        }}
      />
      <input
        type="file"
        accept="image/png,image/jpeg,image/gif,image/webp"
        multiple
        hidden
        bind:this={picker}
        onchange={(event) => {
          insertImages(event.currentTarget.files)
          event.currentTarget.value = ''
        }}
      />
      <div class="bar-end">
      {#if !post && hasWritingAgent}
        <button type="button" class="icon-btn" class:on={writingOpen} aria-label={tr('写作助手')} title={writingOpen ? tr('收起写作助手') : tr('写作助手')} aria-expanded={writingOpen} onclick={() => writingOpen = !writingOpen}><BotMessageSquare size={20} /></button>
      {/if}
      <PostWidthToggle />
      <button class="btn primary publish" disabled={busy || uploading > 0 || !form.title.trim() || !form.body.trim() || (!post && draft.forumId === null)}>
        {busy ? tr('提交中…') : uploading ? tr('上传中…') : post ? tr('保存') : tr('发布')}
      </button></div>
    </div>

    <div class="scroll">
      <div class="content">
        <p class="dateline">
          {#if post}
            {tr('正在编辑 · 修改草稿自动保存在本机')}
          {:else if postable().length === 0}
            {tr('还没有可以发帖的版块')}
          {:else}
            <span>{tr('发布到')}</span>
            <Select small label={tr('版块')} bind:value={draft.forumId} options={forumTree(forums.items)
              .filter(({ forum }) => forumAccess(forum.id).post)
              .map(({ forum }) => ({ value: forum.id, label: forumLabel(forum, forums.items) }))} />
            <span>{tr('· 草稿自动保存在本机')}</span>
          {/if}
        </p>
        <textarea
          class="title"
          aria-label={tr('标题')}
          placeholder={tr('标题')}
          rows="1"
          maxlength="200"
          bind:this={titleBox}
          bind:value={form.title}
          onkeydown={titleKey}
        ></textarea>
        {#if tags.items.length > 0 || form.tags.length > 0}
          <div class="tagline" aria-label={tr('标签')}>
            {#each form.tags as name}
              <span class="chip">#{name}<button type="button" aria-label="{tr('去掉标签')} {name}" onclick={() => (form.tags = form.tags.filter((n) => n !== name))}><X size={12} /></button></span>
            {/each}
            {#if form.tags.length < maxTags && tagOptions.length > 0}
              <span class="add"><Select small action label={tr('添加标签')} placeholder={tr('+ 标签')} options={tagOptions} onchange={(name) => (form.tags = [...form.tags, name])} /></span>
            {/if}
          </div>
        {/if}

        {#if error}
          <p class="error-text" role="alert">{error}</p>
        {/if}

        {#each transfers as item (item.controller)}
          <div class="media-transfer" role="status">
            <span>{item.name}</span>
            <progress max="100" value={item.progress}></progress>
            <button type="button" class="btn small" onclick={() => item.controller.abort()}>{tr('取消上传')}</button>
          </div>
        {/each}
        {#if mode === 'rich'}
          {#await richModule}
            {#each [96, 100, 88, 60] as width}
              <span class="skeleton" style:width="{width}%" style:height="15px"></span>
            {/each}
          {:then module}
            {#if module}
              <module.default
                bind:this={rich}
                bind:value={form.body}
                onselection={selectedWriting}
                onfiles={insertImages}
                onattachments={attachFiles}
                {canUpload}
                onattach={canUpload ? () => filePicker.click() : undefined}
                onpick={() => (canUpload ? picker.click() : (error = noUploads))}
                {uploading}
                placeholder={tr('正文。长文可以用工具栏的 H2、H3 分出小标题。')}
              />
            {/if}
          {:catch}
            <!-- Mostly the site was updated since the page was opened: the
                 editor's file is no longer there under its old name. -->
            <div class="stale" role="alert">
              <p>{tr('编辑器没能加载，多半是网站刚更新过，刷新页面就好。')}{post ? tr('刷新前请先复制正在修改的内容。') : tr('草稿已自动保存，刷新后还在。')}</p>
              <div>
                <button class="btn primary small" type="button" onclick={() => (saveDraft(), location.reload())}>{tr('刷新页面')}</button>
                <button class="btn small" type="button" onclick={() => setMode('markdown')}>{tr('改用 Markdown 继续写')}</button>
              </div>
            </div>
          {/await}
        {:else}
          <div class="markdown-tools" role="toolbar" aria-label={tr('Markdown 编辑工具')}>
      <EmojiPicker class="icon-btn" size={19} onpick={(char) => insertAtCaret(bodyBox, char)} />
      {#if canUpload}
        <button class="icon-btn" type="button" aria-label={tr('插入图片')} title={uploading ? tr('上传中…') : tr('插入图片，也可以直接粘贴或拖入')} aria-disabled={uploading > 0} onclick={() => uploading || picker.click()}>
          <ImagePlus size={19} />
        </button>
      {/if}
      {#if canUpload}
        <button class="icon-btn" type="button" aria-label={tr('添加附件')} title={uploading ? tr('上传中…') : tr('添加附件：文档、压缩包、日志、补丁等')} aria-disabled={uploading > 0} onclick={() => uploading || filePicker.click()}>
          <Paperclip size={19} />
        </button>
      {/if}
          </div>
          <textarea
            class="source"
            aria-label={tr('正文')}
            bind:this={bodyBox}
            bind:value={form.body}
            onselect={selectMarkdown}
            onkeyup={selectMarkdown}
            onmouseup={selectMarkdown}
            onpaste={pasted}
            ondrop={dropped}
            maxlength="100000"
            placeholder={tr('正文，使用 Markdown。长文可以用 ## 分出小标题。')}
          ></textarea>
        {/if}
      </div>
    </div>
  </form>
  {#if !post}
    <WritingAssistant title={tr('写作助手')} draftId={draft.writingId} open={writingOpen} onclose={() => writingOpen = false}
      availableWidth={editorWidth}
      onavailable={(available) => hasWritingAgent = available}
      ondraft={fillWritingDraft}
      selection={writingSelection} onclearselection={() => writingSelection = null} onapply={applyWriting}
      chats={draft.writingChats ?? {}}
      onchat={(agentId, chatId) => draft.writingChats = { ...draft.writingChats, [agentId]: chatId }}
      getContext={() => { writingSnapshot = draftSignature(form); return `你正在辅助用户编写一篇尚未发布的文章。下面是发送此消息时的最新草稿，旧版本以此为准。请根据用户的要求给出建议或 Markdown 正文，不要自行发布文章。\n\n版块：${forums.items.find((f) => f.id === draft.forumId)?.name ?? ''}\n标签：${draft.tags.join('、')}\n\n# ${draft.title}\n\n${draft.body}${writingSelection ? `\n\n用户已选中以下内容，请按本次要求修改这一部分。你的最终回复将自动替换该选区，因此只返回替换内容的 Markdown，不要添加解释或外层代码围栏。选中的图片以 Markdown 图片地址提供。\n\n<selected-content>\n${writingSelection.text}\n</selected-content>` : ''}` }}
      disabled={busy || uploading > 0}
      onappend={(body) => {
        if (busy || uploading > 0) return
        const next = draft.body ? `${draft.body}\n\n${body}` : body
        if (next.length > 100000) { toast(tr('追加后超过正文长度上限，请复制需要的段落')); return }
        draft.body = next
        toast(tr('已追加到正文'))
      }} />
  {/if}
  </div>
</section>

<Dialog bind:open={closingDraft} title={tr('保存这篇草稿吗？')}>
  <p>{tr('保存后可以下次继续写；放弃草稿会清除标题、正文和标签。')}</p>
  <div class="draft-close-actions">
    <button class="btn" onclick={() => closingDraft = false}>{tr('继续编辑')}</button>
    <button class="btn danger" onclick={discardDraft}>{tr('放弃草稿')}</button>
    <button class="btn primary" onclick={keepDraft}>{tr('保存草稿')}</button>
  </div>
</Dialog>

<style>
  .media-transfer { display: flex; align-items: center; gap: 8px; margin-block: 10px; }
  .media-transfer span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .media-transfer progress { width: 30%; accent-color: var(--accent); }

  .markdown-tools { display: flex; align-items: center; gap: 6px; padding: 6px 0; border-bottom: 1px solid var(--border); margin-bottom: 12px; }
  .editor { container: writing-editor / inline-size; }
  .writing-layout { display: flex; flex: 1; min-height: 0; min-width: 0; }
  .writing-layout > form { min-width: 0; container: writing-form / inline-size; }
  @container writing-form (max-width: 599px) {
    .writing-layout .bar { height: auto; min-height: 56px; padding: 8px 12px; }
  }
  @container writing-form (max-width: 359px) {
    .modes { min-width:0; }
    .bar-end { grid-row: 1; grid-column: 3; }
  }
  @container writing-editor (max-width: 899px) {
    .writing-open > form { display: none; }
  }

  .draft-close-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: 20px; }
  /* The same frame as the reading pane, so switching between them is still. */
  .pane,
  form {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }

  .pane {
    background: var(--bg);
  }

  form {
    flex: 1;
  }

  .bar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    flex: none;
    align-items: center;
    gap: 6px;
    height: 56px;
    padding: 0 12px;
  }

  .bar-end { display:flex; align-items:center; justify-self:end; gap:6px; }

  .bar-start { display: flex; align-items: center; gap: 6px; min-width: 0; }

  .publish {
    justify-self: end;
    min-width: 60px;
    height: 28px;
    padding: 0 16px;
    font-size: var(--font-size-secondary, 14px);
    font-weight: 600;
    box-shadow: 0 2px 5px rgb(0 0 0 / 12%);
  }

  .modes { min-width:0; }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content {
    max-width: var(--post-content-max, 740px);
    transition: max-width var(--post-width-duration, 180ms) ease;
    margin: 0 auto;
    padding: 4px 40px 28px;
  }

  .content :global(.markdown) {
    color: var(--text-body);
    font-size: var(--font-size-body, 16px);
    line-height: 1.8;
  }

  .content > .skeleton {
    display: block;
    margin-bottom: 16px;
  }

  .dateline {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-bottom: 8px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    letter-spacing: 0.04em;
    line-height: 1.2;
  }

  textarea {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    outline: none;
    background: none;
    resize: none;
  }

  .title {
    margin-bottom: 14px;
    overflow: hidden;
    font-size: 26px;
    font-weight: 800;
    letter-spacing: -0.015em;
    line-height: 1.25;
  }

  .tagline {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: -8px 0 16px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 1px 4px 1px 8px;
    border-radius: 999px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .chip button {
    display: inline-flex;
    padding: 2px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: inherit;
    cursor: pointer;
  }

  .chip button:hover {
    background: var(--selected);
    color: var(--text);
  }

  .add {
    font-size: var(--font-size-secondary, 12px);
  }

  .title::placeholder,
  .source::placeholder {
    color: var(--placeholder);
  }

  .source {
    min-height: 60vh;
    font: 13px/1.7 var(--mono);
    field-sizing: content;
  }

  .error-text {
    margin-bottom: 12px;
  }

  @media (max-width: 767px) {
    .content {
      padding-right: 20px;
      padding-left: 20px;
    }
  }

  .stale {
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--danger-soft);
    color: var(--danger);
  }

  .stale div {
    display: flex;
    gap: 8px;
    margin-top: 10px;
  }
</style>
