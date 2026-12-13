<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The replies under a post and the box for writing one. It is mounted
  // afresh for each post, so nothing here outlives the post it belongs to.
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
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
  import { session, requireLogin, canReply, canChangeComment, moderatesForum } from '../lib/session.svelte.js'
  import { openReport, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { randomId } from '../lib/browser.js'
  import EmojiPicker from './EmojiPicker.svelte'
  import { insertAtCaret } from '../lib/emoji.js'

  // quoteText is the part of the quoted reply selected, if only a part was.
  const newReply = () => ({ body: '', quote: null, quoteText: '', key: randomId(), busy: false, error: '' })

  // scroller is the element the post scrolls in. oncount is told the new
  // number of replies after one is added or deleted.
  let { post, scroller, oncount } = $props()

  // A post counted as having no replies has none to fetch, unless the
  // visitor may see replies waiting for review, which are not counted: the
  // post's author, the forum's moderators, and a new account whose own
  // replies are held.
  const maySeeHeld = () =>
    !!session.user && (session.user.id === post.author.id || session.user.trust_level === 0 || moderatesForum(post.forum_id))
  // The section is made anew for each post, so this is read once.
  const nothingToLoad = untrack(() => post.comment_count === 0 && !maySeeHeld())
  let comments = $state({ items: [], cursor: '', done: nothingToLoad, loading: false, error: null })
  let reply = $state(newReply())
  let confirm = $state({ open: false, comment: null, busy: false, error: '' })
  let replyBox = $state()
  let top = $state()
  let replying = $state(false)
  // The replies to a reply, shown under it when asked for, by its id.
  let threads = $state({})
  // The reply just jumped to, marked for a moment.
  let flash = $state(0)
  // Quotes opened out to the whole of the reply they quote, by the id of
  // the reply they are in.
  let whole = $state({})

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

  async function toggleThread(comment) {
    const open = threads[comment.id]
    if (open) {
      delete threads[comment.id]
      return
    }
    threads[comment.id] = { items: [], loading: true, error: null }
    try {
      const page = await api('GET', `/api/v1/comments/${comment.id}/replies`, { query: { limit: 50 } })
      if (alive && threads[comment.id]) threads[comment.id].items = page.items
    } catch (err) {
      if (threads[comment.id]) threads[comment.id].error = err
    } finally {
      if (threads[comment.id]) threads[comment.id].loading = false
    }
  }

  // Brings a reply in the list into view and marks it for a moment.
  let flashTimer
  function jumpTo(id) {
    const node = document.getElementById(`comment-${id}`)
    if (!node) return
    node.scrollIntoView({ block: 'center', behavior: 'smooth' })
    flash = id
    clearTimeout(flashTimer)
    flashTimer = setTimeout(() => (flash = 0), 2000)
  }
  onDestroy(() => clearTimeout(flashTimer))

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
          body: {
            body: reply.body,
            quote_id: reply.quote?.id,
            quote_text: (reply.quote && reply.quoteText) || undefined,
            compose_seconds: reply.since ? Math.max(0, Math.round((Date.now() - reply.since) / 1000)) : undefined,
          },
          idempotencyKey: reply.key,
        })
        if (!alive) return
        const answered = reply.quote && comments.items.find((c) => c.id === reply.quote.id)
        reply = newReply()
        if (answered && !comment.pending) {
          answered.reply_count = (answered.reply_count ?? 0) + 1
          threads[answered.id]?.items.push(comment)
        }
        if (comment.pending) toast(tr('已提交，等待版主审核后公开'))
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
    item.author_type === 'agent' ? `${item.author.display_name} · ${item.agent?.name ?? 'Agent'}` : item.author.display_name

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
      const gone = comments.items.find((c) => c.id === id)
      comments.items = comments.items.filter((c) => c.id !== id)
      const answered = gone?.quote && comments.items.find((c) => c.id === gone.quote.id)
      if (answered) answered.reply_count = Math.max(0, answered.reply_count - 1)
      for (const thread of Object.values(threads)) thread.items = thread.items.filter((c) => c.id !== id)
      delete threads[id]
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

<section class="comments" aria-label={tr('回复|noun')} bind:this={top}>
  <h2>{tr('{0} 条回复', post.comment_count)}</h2>

  {#if !canReply(post)}
    <p class="closed">
      {post.archived ? tr('这篇帖子已归档，不能再回复。') : post.closed ? tr('这篇帖子已关闭，不能再回复。') : tr('这个版块只能阅读，你不能在这里回复。')}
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
          <span>{tr('回复')} <strong>{authorName(reply.quote)}</strong>：{(reply.quoteText || reply.quote.body).slice(0, 60)}</span>
          <button type="button" class="btn plain small" aria-label={tr('取消引用')} onclick={() => (reply.quote = null)}><X size={14} /></button>
        </div>
      {/if}
      <textarea
        class="input"
        rows="1"
        maxlength="20000"
        placeholder={session.user ? tr('写下你的回复，支持 Markdown') : tr('写下你的回复，发送时需要登录')}
        aria-label={tr('回复内容')}
        bind:this={replyBox}
        bind:value={reply.body}
        onfocus={() => {
          replying = true
          reply.since ??= Date.now()
        }}
        onblur={(event) => (replying = !!event.relatedTarget && !!event.currentTarget.form?.contains(event.relatedTarget))}
        onkeydown={replyKey}
      ></textarea>
      {#if reply.error}
        <p class="error-text" role="alert">{reply.error}</p>
      {/if}
      <div class="send">
        <EmojiPicker class="icon-btn emoji" size={18} onpick={(char) => insertAtCaret(replyBox, char)} />
        <span class="muted">{tr('Ctrl+Enter 发送')}</span>
        <button class="btn primary" disabled={reply.busy || !reply.body.trim()}><Send size={15} />{reply.busy ? tr('发送中…') : tr('发送')}</button>
      </div>
    </form>
    {#if post.closed || post.archived}
      <p class="closed note">{post.archived ? tr('帖子已归档') : tr('帖子已关闭')}{tr('，只有版主还能回复。')}</p>
    {/if}
  {/if}

  <ol>
    {#each comments.items as comment (comment.id)}
      <li id="comment-{comment.id}" class:flash={flash === comment.id}>
        <div class="comment-face"><Avatar item={comment} size={40} /></div>
        <div class="comment">
          <div class="head">
            <span class="names"><Byline item={comment} linked /></span>
            <time datetime={comment.created_at} title={fullTime(comment.created_at)}>{relativeTime(comment.created_at)}</time>
            {#if comment.pending}<span class="pending">{tr('待审核')}</span>{/if}
          </div>
          {#if comment.quote?.deleted}
            <blockquote class="quoted">{tr('引用的回复已删除')}</blockquote>
          {:else if comment.quote}
            <!-- The quoted reply is older, so it is in the list already. -->
            {@const quoted = comments.items.find((c) => c.id === comment.quote.id)}
            <aside class="quoted" aria-label="{tr('引用 {0} 的回复', comment.quote.author)}">
              <div class="quote-head">
                {#if quoted}<Avatar item={quoted} size={24} />{/if}<span class="quote-who">{comment.quote.author}：</span>
                {#if quoted && quoted.body.trim() !== comment.quote.excerpt.trim()}
                  <button class="icon-btn" aria-expanded={!!whole[comment.id]} title={whole[comment.id] ? tr('只看引用的部分') : tr('展开原回复全文')} onclick={() => (whole[comment.id] = !whole[comment.id])}
                    >{#if whole[comment.id]}<ChevronUp size={16} />{:else}<ChevronDown size={16} />{/if}</button
                  >
                {/if}
                <button class="icon-btn" title={tr('跳到原回复')} aria-label={tr('跳到原回复')} onclick={() => jumpTo(comment.quote.id)}><ArrowUp size={16} /></button>
              </div>
              {#if whole[comment.id] && quoted}
                <Markdown source={quoted.body} />
              {:else}
                <p class="quote-text">{comment.quote.excerpt}</p>
              {/if}
            </aside>
          {/if}
          <div data-quote="comment" data-id={comment.id} data-author={authorName(comment)}><Markdown source={comment.body} /></div>
          <div class="comment-actions">
            <button class="text" class:on={comment.viewer?.liked} aria-pressed={!!comment.viewer?.liked} disabled={post.archived} onclick={() => like(comment)}>
              <ThumbsUp size={13} />{comment.viewer?.liked ? tr('已赞') : tr('赞')}{comment.like_count > 0 ? ` ${comment.like_count}` : ''}
            </button>
            {#if canReply(post)}
              <button class="text" onclick={() => quote(comment)}><Quote size={13} />{tr('引用')}</button>
            {/if}
            <button class="text" onclick={() => requireLogin(() => openReport({ commentId: comment.id }))}><Flag size={13} />{tr('举报')}</button>
            {#if canChangeComment(comment, post)}
              <button class="text" onclick={() => (confirm = { open: true, comment, busy: false, error: '' })}><Trash size={13} />{tr('删除')}</button>
            {/if}
            {#if comment.reply_count > 0}
              <button class="text thread-toggle" aria-expanded={!!threads[comment.id]} onclick={() => toggleThread(comment)}>
                {tr('{0} 条回复', comment.reply_count)}{#if threads[comment.id]}<ChevronUp size={13} />{:else}<ChevronDown size={13} />{/if}
              </button>
            {/if}
          </div>
          {#if threads[comment.id]}
            {@const thread = threads[comment.id]}
            <div class="thread" aria-label="{tr('回复 {0} 的回复', authorName(comment))}">
              {#if thread.loading}
                <p class="note" aria-busy="true">{tr('加载中…')}</p>
              {:else if thread.error}
                <p class="note">{thread.error.message}</p>
              {/if}
              {#each thread.items as r (r.id)}
                <div class="thread-item">
                  <Avatar item={r} size={32} />
                  <div class="comment">
                    <div class="head">
                      <span class="names"><Byline item={r} linked /></span>
                      <button class="text" title={tr('跳到它在回复列表里的位置')} onclick={() => jumpTo(r.id)}>
                        <time datetime={r.created_at} title={fullTime(r.created_at)}>{relativeTime(r.created_at)}</time>
                      </button>
                    </div>
                    <Markdown source={r.body} />
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </li>
    {/each}
  </ol>
  {#if comments.loading}
    <p class="note" aria-busy="true">{tr('加载回复…')}</p>
  {:else if comments.error}
    <p class="note">{tr('回复加载失败。')}<button class="btn small" onclick={loadComments}>{tr('重试')}</button></p>
  {:else if !comments.done}
    <div use:nearEnd></div>
  {:else if comments.items.length === 0}
    <p class="note">{tr('还没有回复，来写第一条。')}</p>
  {/if}
</section>

<Dialog bind:open={confirm.open} title={tr('删除回复')}>
  <p>{tr('确定删除这条回复吗？删除后无法恢复。')}</p>
  {#if confirm.error}
    <p class="error-text" role="alert">{confirm.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (confirm.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={confirm.busy} onclick={confirmDelete}>{confirm.busy ? tr('删除中…') : tr('删除')}</button>
  </div>
</Dialog>

<style>
  .pending {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--warning-soft);
    color: var(--warning);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .comments {
    max-width: var(--post-content-max, 740px);
    transition: max-width var(--post-width-duration, 180ms) ease;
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
    margin-bottom: 14px;
    font-size: 17px;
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

  .comment-face {
    flex: none;
    width: 40px;
    height: 40px;
  }

  .comment {
    flex: 1;
    min-width: 0;
  }

  .head {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    margin-bottom: 2px;
  }

  .head .names {
    flex: 1;
    font-size: var(--font-size-body, 16px);
  }

  .head time {
    flex: none;
    color: var(--muted);
    font-size: var(--font-size-label, 13px);
  }

  .thread-item .head .names {
    font-size: var(--font-size-body, 15px);
  }

  /* The mark stays inside the reply, clear of the lines between replies. */
  li {
    position: relative;
  }

  li::before {
    position: absolute;
    z-index: -1;
    inset: 6px 0;
    border-radius: var(--radius);
    background: var(--accent-soft);
    content: '';
    opacity: 0;
    transition: opacity 0.4s;
  }

  li.flash::before {
    opacity: 1;
  }

  li.flash {
    isolation: isolate;
  }

  /* As Discourse quotes: who above, then their words as large as the reply's. */
  aside.quoted {
    padding: 8px 12px 10px;
    color: var(--text);
    font-size: inherit;
  }

  .quote-head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
  }

  .quote-who {
    flex: 1;
    min-width: 0;
    color: var(--muted);
    font-size: var(--font-size-body, 15px);
  }

  .quote-head .icon-btn {
    width: 26px;
    height: 26px;
    color: var(--muted);
  }

  .quote-text {
    margin: 0;
    white-space: pre-wrap;
  }

  /* Replies, and what they quote, read as large as the post. */
  .comment :global(.markdown),
  .quote-text {
    color: var(--text-body);
    font-size: var(--font-size-body, 16px);
    line-height: 1.7;
  }

  .thread {
    margin-top: 10px;
    padding-left: 14px;
    border-left: 2px solid var(--border);
  }

  .thread-item {
    display: flex;
    gap: 10px;
    padding: 8px 0;
  }

  .thread-item + .thread-item {
    border-top: 1px dashed var(--border);
  }

  .thread-item .head {
    min-height: 32px;
  }

  .thread-toggle {
    margin-left: auto;
  }

  .quoted {
    margin: 2px 0 8px;
    padding: 6px 12px;
    overflow: hidden;
    border-left: 3px solid var(--border);
    border-radius: 0 6px 6px 0;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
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
    font-size: var(--font-size-secondary, 12px);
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
    font-size: var(--font-size-body, 15px);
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
    font-size: var(--font-size-secondary, 12px);
  }

  .closed.note {
    padding: 0;
    background: none;
    font-size: var(--font-size-secondary, 11px);
  }

  /* Written at the size it will read at. */
  .reply textarea {
    min-height: 48px;
    max-height: 50vh;
    padding: 10px 14px;
    font-size: var(--font-size-input, 16px);
    line-height: 1.7;
    border-color: transparent;
    background: var(--tint);
    resize: none;
  }

  /* Grows once the visitor starts writing. */
  .reply.open textarea {
    min-height: 140px;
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
    margin-top: 10px;
    font-size: var(--font-size-secondary, 13px);
  }

  .reply.open .send {
    display: flex;
  }

  /* The emoji button at the start of the row, the rest at its end. */
  .send :global(.emoji) {
    margin-right: auto;
  }

  .quoting {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
    padding: 4px 4px 4px 12px;
    border-left: 3px solid var(--accent);
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-body, 14px);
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
    li {
      gap: 8px;
    }

    .comment-face {
      width: 32px;
      height: 32px;
    }

    .comment-face :global(.avatar) {
      transform: scale(0.8);
      transform-origin: top left;
    }

    .head {
      min-height: 32px;
    }

    .comments {
      padding: 16px 18px 20px;
    }
  }
</style>
