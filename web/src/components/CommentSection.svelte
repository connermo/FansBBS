<script>
  // The replies under a post and the box for writing one. It is mounted
  // afresh for each post, so nothing here outlives the post it belongs to.
  import Flag from '@lucide/svelte/icons/flag'
  import Quote from '@lucide/svelte/icons/quote'
  import Send from '@lucide/svelte/icons/send'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import Trash from '@lucide/svelte/icons/trash'
  import X from '@lucide/svelte/icons/x'
  import { onDestroy, tick, untrack } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Byline from './Byline.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { session, requireLogin, canReply, canChangeComment } from '../lib/session.svelte.js'
  import { openReport, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { randomId } from '../lib/browser.js'

  // quoteText is the part of the quoted reply selected, if only a part was.
  const newReply = () => ({ body: '', quote: null, quoteText: '', key: randomId(), busy: false, error: '' })

  // scroller is the element the post scrolls in. oncount is told the new
  // number of replies after one is added or deleted.
  let { post, scroller, oncount } = $props()

  let comments = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let reply = $state(newReply())
  let confirm = $state({ open: false, comment: null, busy: false, error: '' })
  let replyBox = $state()
  let top = $state()
  let replying = $state(false)

  // Cleared when the visitor moves on, so that late responses are dropped.
  let alive = true
  onDestroy(() => (alive = false))

  loadComments()

  // Logging in or out changes which replies the visitor has liked. They are
  // refreshed in place so that a reply being written is left alone.
  let viewerId = session.user?.id
  $effect(() => {
    const id = session.user?.id
    if (id === viewerId) return
    viewerId = id
    untrack(refreshViewer)
  })

  async function refreshViewer() {
    if (!session.user) {
      for (const comment of comments.items) comment.viewer = undefined
      return
    }
    try {
      const page = await api('GET', `/api/v1/posts/${post.id}/comments`, { query: { limit: 100 } })
      if (!alive) return
      const liked = new Map(page.items.map((c) => [c.id, c.viewer]))
      for (const comment of comments.items) comment.viewer = liked.get(comment.id) ?? { liked: false }
    } catch {
      // The buttons then start from "not liked", which the server corrects.
    }
  }

  async function loadComments() {
    if (comments.loading || comments.done) return
    comments.loading = true
    comments.error = null
    try {
      const page = await api('GET', `/api/v1/posts/${post.id}/comments`, {
        query: { cursor: comments.cursor, limit: 50 },
      })
      if (!alive) return
      const seen = new Set(comments.items.map((c) => c.id))
      comments.items.push(...page.items.filter((c) => !seen.has(c.id)))
      comments.cursor = page.next_cursor ?? ''
      comments.done = !page.next_cursor
    } catch (err) {
      comments.error = err
    } finally {
      comments.loading = false
    }
  }

  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadComments(), {
      root: scroller,
      rootMargin: '400px',
    })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }

  function sendReply() {
    if (!reply.body.trim() || reply.busy) return
    requireLogin(async () => {
      reply.busy = true
      reply.error = ''
      try {
        // The key makes a retry after a lost response return the same comment.
        const comment = await api('POST', `/api/v1/posts/${post.id}/comments`, {
          body: { body: reply.body, quote_id: reply.quote?.id, quote_text: (reply.quote && reply.quoteText) || undefined },
          idempotencyKey: reply.key,
        })
        if (!alive) return
        reply = newReply()
        if (comment.pending) toast('已提交，等待版主审核后公开')
        else oncount(post.comment_count + 1)
        // Comments are in time order: the new one belongs after any pages
        // not fetched yet.
        while (!comments.done && !comments.error && alive) await loadComments()
        if (!alive) return
        if (!comments.items.some((c) => c.id === comment.id)) comments.items.push(comment)
        await tick()
        scroller?.scrollTo({ top: scroller.scrollHeight })
      } catch (err) {
        reply.error = err.message
      } finally {
        reply.busy = false
      }
    })
  }

  function replyKey(event) {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault()
      sendReply()
    }
  }

  function quote(comment) {
    reply.quote = comment
    reply.quoteText = ''
    focusReply()
  }

  // Text selected on the page: part of a reply becomes what this reply
  // answers, part of the post a Markdown quote in it.
  export async function quoteText({ text, commentId }) {
    const comment = commentId && comments.items.find((c) => c.id === commentId)
    if (comment) {
      reply.quote = comment
      reply.quoteText = text
    } else {
      const quoted = text
        .split('\n')
        .map((line) => ('> ' + line).trimEnd())
        .join('\n')
      reply.body = (reply.body.trim() ? reply.body.trimEnd() + '\n\n' : '') + quoted + '\n\n'
    }
    focusReply()
    await tick()
    replyBox?.setSelectionRange(reply.body.length, reply.body.length)
  }

  // Brings the reply box into view, ready to type in.
  export function focusReply() {
    top?.scrollIntoView({ block: 'start' })
    replyBox?.focus({ preventScroll: true })
  }

  const authorName = (item) =>
    item.author_type === 'agent' ? `${item.author.display_name}·${item.agent?.name ?? 'Agent'}` : item.author.display_name

  function like(comment) {
    requireLogin(async () => {
      const on = !comment.viewer?.liked
      try {
        const result = await api(on ? 'PUT' : 'DELETE', `/api/v1/comments/${comment.id}/like`)
        comment.like_count = result.like_count
        comment.viewer = { liked: result.liked }
      } catch (err) {
        toast(err.message)
      }
    })
  }

  async function confirmDelete() {
    confirm.busy = true
    confirm.error = ''
    try {
      const id = confirm.comment.id
      await api('DELETE', `/api/v1/comments/${id}`)
      comments.items = comments.items.filter((c) => c.id !== id)
      if (reply.quote?.id === id) reply.quote = null
      oncount(Math.max(0, post.comment_count - 1))
      confirm.open = false
    } catch (err) {
      confirm.error = err.message
    } finally {
      confirm.busy = false
    }
  }
</script>

<section class="comments" aria-label="回复" bind:this={top}>
  <h2>{post.comment_count} 条回复</h2>

  {#if !canReply(post)}
    <p class="closed">
      {post.archived ? '这篇帖子已归档，不能再回复。' : post.closed ? '这篇帖子已关闭，不能再回复。' : '这个版块只能阅读，你不能在这里回复。'}
    </p>
  {:else}
    <form
      class="reply"
      class:open={replying || reply.body || reply.quote}
      onsubmit={(event) => {
        event.preventDefault()
        sendReply()
      }}
    >
      {#if reply.quote}
        <div class="quoting">
          <span>引用 <strong>{authorName(reply.quote)}</strong>：{(reply.quoteText || reply.quote.body).slice(0, 60)}</span>
          <button type="button" class="btn plain small" aria-label="取消引用" onclick={() => (reply.quote = null)}><X size={14} /></button>
        </div>
      {/if}
      <textarea
        class="input"
        rows="1"
        maxlength="20000"
        placeholder={session.user ? '写下你的回复，支持 Markdown' : '写下你的回复，发送时需要登录'}
        aria-label="回复内容"
        bind:this={replyBox}
        bind:value={reply.body}
        onfocus={() => (replying = true)}
        onblur={() => (replying = false)}
        onkeydown={replyKey}
      ></textarea>
      {#if reply.error}
        <p class="error-text" role="alert">{reply.error}</p>
      {/if}
      <div class="send">
        <span class="muted">Ctrl+Enter 发送</span>
        <button class="btn primary small" disabled={reply.busy || !reply.body.trim()}><Send size={14} />{reply.busy ? '发送中…' : '发送'}</button>
      </div>
    </form>
    {#if post.closed || post.archived}
      <p class="closed note">{post.archived ? '帖子已归档' : '帖子已关闭'}，只有版主还能回复。</p>
    {/if}
  {/if}

  <ol>
    {#each comments.items as comment (comment.id)}
      <li>
        <Avatar item={comment} size={32} />
        <div class="comment">
          <div class="head">
            <span class="names"><Byline item={comment} linked /></span>
            <time datetime={comment.created_at} title={fullTime(comment.created_at)}>{relativeTime(comment.created_at)}</time>
            {#if comment.pending}<span class="pending">待审核</span>{/if}
          </div>
          {#if comment.quote}
            <blockquote class="quoted">
              {#if comment.quote.deleted}
                引用的回复已删除
              {:else}
                <strong>{comment.quote.author}</strong>：{comment.quote.excerpt}
              {/if}
            </blockquote>
          {/if}
          <div data-quote="comment" data-id={comment.id} data-author={authorName(comment)}><Markdown source={comment.body} /></div>
          <div class="comment-actions">
            <button class="text" class:on={comment.viewer?.liked} aria-pressed={!!comment.viewer?.liked} disabled={post.archived} onclick={() => like(comment)}>
              <ThumbsUp size={13} />{comment.viewer?.liked ? '已赞' : '赞'}{comment.like_count > 0 ? ` ${comment.like_count}` : ''}
            </button>
            {#if canReply(post)}
              <button class="text" onclick={() => quote(comment)}><Quote size={13} />引用</button>
            {/if}
            <button class="text" onclick={() => requireLogin(() => openReport({ commentId: comment.id }))}><Flag size={13} />举报</button>
            {#if canChangeComment(comment, post)}
              <button class="text" onclick={() => (confirm = { open: true, comment, busy: false, error: '' })}><Trash size={13} />删除</button>
            {/if}
          </div>
        </div>
      </li>
    {/each}
  </ol>
  {#if comments.loading}
    <p class="note" aria-busy="true">加载回复…</p>
  {:else if comments.error}
    <p class="note">回复加载失败。<button class="btn small" onclick={loadComments}>重试</button></p>
  {:else if !comments.done}
    <div use:nearEnd></div>
  {:else if comments.items.length === 0}
    <p class="note">还没有回复，来写第一条。</p>
  {/if}
</section>

<Dialog bind:open={confirm.open} title="删除回复">
  <p>确定删除这条回复吗？删除后无法恢复。</p>
  {#if confirm.error}
    <p class="error-text" role="alert">{confirm.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (confirm.open = false)}>取消</button>
    <button class="btn danger" disabled={confirm.busy} onclick={confirmDelete}>{confirm.busy ? '删除中…' : '删除'}</button>
  </div>
</Dialog>

<style>
  .pending {
    padding: 0 6px;
    border-radius: 4px;
    background: #fbefd5;
    color: #7a5200;
    font-size: 11px;
    font-weight: 600;
  }

  .comments {
    max-width: 740px;
    margin: 0 auto;
    padding: 24px 40px 28px;
    border-top: 1px solid var(--border);
  }

  .names {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-weight: 600;
  }

  h2 {
    margin-bottom: 12px;
    font-size: 14px;
  }

  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    gap: 12px;
    padding: 14px 0;
  }

  li + li {
    border-top: 1px solid var(--border);
  }

  .comment {
    flex: 1;
    min-width: 0;
  }

  .head {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 28px;
    margin-bottom: 2px;
  }

  .head .names {
    flex: 1;
  }

  .head time {
    flex: none;
    color: var(--muted);
    font-size: 12px;
  }

  .quoted {
    margin: 2px 0 8px;
    padding: 6px 12px;
    overflow: hidden;
    border-left: 3px solid var(--border);
    border-radius: 0 6px 6px 0;
    background: var(--tint);
    color: var(--muted);
    font-size: 12px;
    overflow-wrap: anywhere;
  }

  .comment-actions {
    display: flex;
    gap: 14px;
    margin-top: 6px;
  }

  .text {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--muted);
    cursor: pointer;
    font-size: 12px;
  }

  .text:hover {
    color: var(--text);
  }

  .text.on {
    color: var(--accent);
    font-weight: 600;
  }

  .note {
    padding: 12px 0;
    color: var(--muted);
  }

  .reply {
    margin-bottom: 6px;
  }

  .closed {
    margin-bottom: 12px;
    padding: 10px 12px;
    border-radius: var(--radius);
    background: var(--tint);
    color: var(--muted);
    font-size: 12px;
  }

  .closed.note {
    padding: 0;
    background: none;
    font-size: 11px;
  }

  .reply textarea {
    min-height: 40px;
    max-height: 50vh;
    border-color: transparent;
    background: var(--tint);
    resize: none;
  }

  /* Grows once the visitor starts writing. */
  .reply.open textarea {
    min-height: 112px;
    border-color: var(--border);
    background: var(--surface);
    resize: vertical;
  }

  .reply .error-text {
    margin-top: 6px;
  }

  .send {
    display: none;
    align-items: center;
    justify-content: flex-end;
    gap: 12px;
    margin-top: 8px;
    font-size: 12px;
  }

  .reply.open .send {
    display: flex;
  }

  .quoting {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
    padding: 2px 4px 2px 12px;
    border-left: 3px solid var(--accent);
    background: var(--tint);
    color: var(--muted);
    font-size: 12px;
  }

  .quoting span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .comments {
      padding: 16px 18px 20px;
    }
  }
</style>
