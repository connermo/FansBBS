<script>
  import { untrack } from 'svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { forums, postAdded, postChanged } from '../lib/feed.svelte.js'
  import { route, navigate, postPath } from '../lib/router.svelte.js'
  import { composer, toast } from '../lib/ui.svelte.js'

  const blank = () => ({ forumId: null, title: '', body: '', key: crypto.randomUUID() })

  // An unfinished new post survives closing the dialog; it is cleared once
  // published.
  let draft = $state(blank())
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
      } else if (!forums.items.some((f) => f.id === draft.forumId)) {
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
        navigate(postPath(route.page === 'forum' ? route.forumId : saved.forum_id, saved.id))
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
        <span class="hint">正文使用 Markdown</span>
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
