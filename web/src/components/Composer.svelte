<script>
  import { untrack } from 'svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { forums, postAdded, postChanged } from '../lib/feed.svelte.js'
  import { route, navigate, postHref } from '../lib/router.svelte.js'
  import { composer, toast } from '../lib/ui.svelte.js'

  const draftKey = 'fansbbs.draft'
  const blank = () => ({ forumId: null, title: '', body: '', key: crypto.randomUUID() })

  function storedDraft() {
    try {
      const saved = JSON.parse(localStorage.getItem(draftKey))
      if (typeof saved?.title === 'string' && typeof saved.body === 'string') return { ...blank(), ...saved }
    } catch {
      // No usable draft.
    }
    return blank()
  }

  // An unfinished new post is kept in the browser, so it survives closing
  // the dialog or the page; it is cleared once published.
  let draft = $state(storedDraft())
  let saveTimer

  $effect(() => {
    const snapshot = JSON.stringify({ forumId: draft.forumId, title: draft.title, body: draft.body, key: draft.key })
    clearTimeout(saveTimer)
    saveTimer = setTimeout(() => {
      try {
        if (draft.title || draft.body) localStorage.setItem(draftKey, snapshot)
        else localStorage.removeItem(draftKey)
      } catch {
        // The draft then lasts until the page is closed.
      }
    }, 500)
  })
  let editing = $state({ title: '', body: '' })
  let preview = $state(false)
  let busy = $state(false)
  let error = $state('')

  const post = $derived(composer.post)
  const form = $derived(post ? editing : draft)

  $effect(() => {
    if (!composer.open) return
    untrack(() => {
      preview = false
      error = ''
      if (post) {
        editing = { title: post.title, body: post.body }
      } else if ((!draft.title && !draft.body) || !forums.items.some((f) => f.id === draft.forumId)) {
        draft.forumId = route.forumId ?? forums.items[0]?.id ?? null
      }
    })
  })

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      const fields = { title: form.title.trim(), body: form.body }
      if (post) {
        const saved = await api('PATCH', `/api/v1/posts/${post.id}`, { body: fields })
        postChanged(saved)
        composer.onSaved?.(saved)
        composer.open = false
        toast('已保存')
      } else {
        // The key makes a retry after a lost response return the same post.
        const saved = await api('POST', '/api/v1/posts', {
          body: { forum_id: draft.forumId, ...fields },
          idempotencyKey: draft.key,
        })
        draft = blank()
        postAdded(saved)
        composer.open = false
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

<Dialog bind:open={composer.open} title={post ? '编辑帖子' : '发帖'} wide>
  {#if !post && forums.items.length === 0}
    <p class="muted">还没有可以发帖的版块。</p>
  {:else}
    <form onsubmit={submit}>
      {#if !post}
        <label class="field">
          <span>版块</span>
          <select class="input" bind:value={draft.forumId} required>
            {#each forums.items as forum (forum.id)}
              <option value={forum.id}>{forum.name}</option>
            {/each}
          </select>
        </label>
      {/if}

      <label class="field">
        <span>标题</span>
        <input class="input" bind:value={form.title} required maxlength="200" />
      </label>

      <div class="tabs" role="tablist">
        <button type="button" role="tab" aria-selected={!preview} class:on={!preview} onclick={() => (preview = false)}>编辑</button>
        <button type="button" role="tab" aria-selected={preview} class:on={preview} onclick={() => (preview = true)}>预览</button>
        <span class="hint">{post ? '正文使用 Markdown' : '正文使用 Markdown，草稿自动保存在本机'}</span>
      </div>

      {#if preview}
        <div class="preview" role="tabpanel">
          {#if form.body.trim()}
            <Markdown source={form.body} />
          {:else}
            <p class="muted">还没有内容。</p>
          {/if}
        </div>
      {:else}
        <textarea
          class="input body"
          role="tabpanel"
          aria-label="正文"
          bind:value={form.body}
          required
          maxlength="100000"
          placeholder="正文会按标题和段落切分后进入知识库，写清楚小标题有助于被检索到。"
        ></textarea>
      {/if}

      {#if error}
        <p class="error-text" role="alert">{error}</p>
      {/if}

      <div class="actions">
        <button class="btn" type="button" onclick={() => (composer.open = false)}>取消</button>
        <button class="btn primary" disabled={busy || !form.title.trim() || !form.body.trim()}>
          {busy ? '提交中…' : post ? '保存' : '发布'}
        </button>
      </div>
    </form>
  {/if}
</Dialog>

<style>
  .tabs {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-bottom: 8px;
  }

  .tabs button {
    padding: 4px 12px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .tabs button.on {
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-weight: 600;
  }

  .hint {
    margin-left: auto;
    color: var(--muted);
    font-size: 13px;
  }

  .body,
  .preview {
    height: min(46vh, 420px);
  }

  .body {
    font-family: var(--mono);
    font-size: 13px;
    resize: none;
  }

  .preview {
    padding: 10px 14px;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .error-text {
    margin-top: 10px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
</style>
