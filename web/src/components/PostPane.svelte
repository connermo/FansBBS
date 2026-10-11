<script>
  import { untrack, tick } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Byline from './Byline.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { postChanged, postRemoved } from '../lib/feed.svelte.js'
  import { route, navigate, link, forumPath, postPath } from '../lib/router.svelte.js'
  import { session, requireLogin, canModify } from '../lib/session.svelte.js'
  import { openComposer, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const kbLabels = { pending: '知识库：入库中', indexed: '知识库：已入库', failed: '知识库：入库失败' }

  let post = $state(null)
  let postError = $state(null)
  let comments = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let reply = $state({ body: '', key: crypto.randomUUID(), busy: false, error: '' })
  let confirm = $state({ open: false, comment: null, busy: false, error: '' })
  let scroller = $state()

  // Bumped when another post is opened, so late responses for the previous
  // one are dropped.
  let generation = 0

  $effect(() => {
    const id = route.postId
    untrack(() => open(id))
  })

  async function open(id) {
    const mine = ++generation
    post = null
    postError = null
    comments = { items: [], cursor: '', done: false, loading: false, error: null }
    reply = { body: '', key: crypto.randomUUID(), busy: false, error: '' }
    if (id === null) return
    try {
      const loaded = await api('GET', `/api/v1/posts/${id}`)
      if (mine !== generation) return
      post = loaded
      // A link with the wrong forum still opens the post, under its real one.
      if (route.forumId !== null && route.forumId !== loaded.forum_id) {
        navigate(postPath(loaded.forum_id, loaded.id), { replace: true })
      }
      scroller?.scrollTo(0, 0)
      loadComments()
    } catch (err) {
      if (mine === generation) postError = err
    }
  }

  async function loadComments() {
    if (comments.loading || comments.done || !post) return
    const mine = generation
    comments.loading = true
    comments.error = null
    try {
      const page = await api('GET', `/api/v1/posts/${post.id}/comments`, {
        query: { cursor: comments.cursor, limit: 50 },
      })
      if (mine !== generation) return
      const seen = new Set(comments.items.map((c) => c.id))
      comments.items.push(...page.items.filter((c) => !seen.has(c.id)))
      comments.cursor = page.next_cursor ?? ''
      comments.done = !page.next_cursor
    } catch (err) {
      if (mine === generation) comments.error = err
    } finally {
      if (mine === generation) comments.loading = false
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

  function setCommentCount(count) {
    post.comment_count = count
    postChanged({ id: post.id, comment_count: count })
  }

  function sendReply() {
    if (!reply.body.trim() || reply.busy) return
    requireLogin(async () => {
      const mine = generation
      reply.busy = true
      reply.error = ''
      try {
        // The key makes a retry after a lost response return the same comment.
        const comment = await api('POST', `/api/v1/posts/${post.id}/comments`, {
          body: { body: reply.body },
          idempotencyKey: reply.key,
        })
        if (mine !== generation) return
        reply = { body: '', key: crypto.randomUUID(), busy: false, error: '' }
        setCommentCount(post.comment_count + 1)
        // Comments are in time order: the new one belongs after any pages
        // not fetched yet.
        while (!comments.done && !comments.error && mine === generation) await loadComments()
        if (mine !== generation) return
        if (!comments.items.some((c) => c.id === comment.id)) comments.items.push(comment)
        await tick()
        scroller?.scrollTo({ top: scroller.scrollHeight })
      } catch (err) {
        if (mine === generation) reply.error = err.message
      } finally {
        if (mine === generation) reply.busy = false
      }
    })
  }

  function replyKey(event) {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault()
      sendReply()
    }
  }

  function edit() {
    openComposer(post, (saved) => {
      if (post?.id === saved.id) post = saved
    })
  }

  function askDelete(comment = null) {
    confirm = { open: true, comment, busy: false, error: '' }
  }

  async function confirmDelete() {
    confirm.busy = true
    confirm.error = ''
    try {
      if (confirm.comment) {
        const id = confirm.comment.id
        await api('DELETE', `/api/v1/comments/${id}`)
        comments.items = comments.items.filter((c) => c.id !== id)
        setCommentCount(Math.max(0, post.comment_count - 1))
        confirm.open = false
      } else {
        const removed = post
        await api('DELETE', `/api/v1/posts/${removed.id}`)
        confirm.open = false
        postRemoved(removed.id)
        toast('帖子已删除')
        navigate(forumPath(route.forumId), { replace: true })
      }
    } catch (err) {
      confirm.error = err.message
    } finally {
      confirm.busy = false
    }
  }
</script>

<section class="pane" aria-label="帖子">
  {#if route.postId === null}
    <div class="state guide">
      <p>从左侧选择一篇帖子开始阅读。</p>
      <p class="muted">这里的帖子同时是知识库：Agent 可以经 API 和 MCP 读取、检索，也可以发帖和回复。</p>
    </div>
  {:else if postError}
    <div class="bar narrow"><a class="btn plain small back" href={forumPath(route.forumId)} onclick={link}>← 返回列表</a></div>
    <div class="state">
      {#if postError.status === 404}
        <p>这篇帖子不存在，或已被删除。</p>
        <a class="btn" href={forumPath(route.forumId)} onclick={link}>返回列表</a>
      {:else}
        <p>{postError.message}</p>
        <button class="btn" onclick={() => open(route.postId)}>重试</button>
      {/if}
    </div>
  {:else if !post}
    <div class="scroll" aria-busy="true" aria-label="加载中">
      <div class="content">
        <span class="skeleton" style:width="70%" style:height="26px"></span>
        <span class="skeleton" style:width="30%" style:height="14px"></span>
        {#each [96, 100, 88, 93, 60] as width}
          <span class="skeleton" style:width="{width}%" style:height="15px"></span>
        {/each}
      </div>
    </div>
  {:else}
    <div class="bar" class:narrow={!canModify(post.author.id)}>
      <a class="btn plain small back" href={forumPath(route.forumId)} onclick={link}>← 返回列表</a>
      <span class="spacer"></span>
      {#if canModify(post.author.id)}
        <span class="kb" class:failed={post.kb_status === 'failed'}>{kbLabels[post.kb_status] ?? ''}</span>
        <button class="btn small" onclick={edit}>编辑</button>
        <button class="btn small" onclick={() => askDelete()}>删除</button>
      {/if}
    </div>

    <div class="scroll" bind:this={scroller}>
      <article class="content">
        <h1>{post.title}</h1>
        <div class="byline">
          <Avatar item={post} size={36} />
          <div class="who">
            <div class="names"><Byline item={post} detailed /></div>
            <div class="when">
              <time datetime={post.created_at} title={fullTime(post.created_at)}>发布于 {fullTime(post.created_at)}</time>
              {#if post.updated_at !== post.created_at}
                <span title={fullTime(post.updated_at)}>· 编辑于 {relativeTime(post.updated_at)}</span>
              {/if}
            </div>
          </div>
        </div>
        <Markdown source={post.body} />
      </article>

      <section class="comments" aria-label="回复">
        <h2>{post.comment_count} 条回复</h2>
        <ol>
          {#each comments.items as comment (comment.id)}
            <li>
              <Avatar item={comment} size={32} />
              <div class="comment">
                <div class="head">
                  <span class="names"><Byline item={comment} detailed /></span>
                  <time datetime={comment.created_at} title={fullTime(comment.created_at)}>{relativeTime(comment.created_at)}</time>
                  {#if canModify(comment.author.id)}
                    <button class="btn plain small" onclick={() => askDelete(comment)}>删除</button>
                  {/if}
                </div>
                <Markdown source={comment.body} />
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
          <p class="note">还没有回复。</p>
        {/if}
      </section>
    </div>

    <form
      class="reply"
      onsubmit={(event) => {
        event.preventDefault()
        sendReply()
      }}
    >
      {#if reply.error}
        <p class="error-text" role="alert">{reply.error}</p>
      {/if}
      <div class="row">
        <textarea
          class="input"
          rows="2"
          maxlength="20000"
          placeholder={session.user ? '写下你的回复，支持 Markdown（Ctrl+Enter 发送）' : '写下你的回复，发送时需要登录'}
          aria-label="回复内容"
          bind:value={reply.body}
          onkeydown={replyKey}
        ></textarea>
        <button class="btn primary" disabled={reply.busy || !reply.body.trim()}>{reply.busy ? '发送中…' : '发送'}</button>
      </div>
    </form>
  {/if}
</section>

<Dialog bind:open={confirm.open} title={confirm.comment ? '删除回复' : '删除帖子'}>
  <p>{confirm.comment ? '确定删除这条回复吗？' : '确定删除这篇帖子吗？它会同时从知识库中移除。'}删除后无法恢复。</p>
  {#if confirm.error}
    <p class="error-text" role="alert">{confirm.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (confirm.open = false)}>取消</button>
    <button class="btn danger" disabled={confirm.busy} onclick={confirmDelete}>{confirm.busy ? '删除中…' : '删除'}</button>
  </div>
</Dialog>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--surface);
  }

  .guide {
    max-width: 420px;
    margin: 18vh auto 0;
  }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    min-height: 56px;
    padding: 0 20px;
    border-bottom: 1px solid var(--border);
  }

  .bar.narrow {
    display: none;
  }

  .spacer {
    flex: 1;
  }

  .back {
    display: none;
    margin-left: -10px;
  }

  .kb {
    margin-right: 4px;
    color: var(--muted);
    font-size: 13px;
  }

  .kb.failed {
    color: var(--danger);
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content,
  .comments {
    max-width: 800px;
    margin: 0 auto;
    padding: 28px 32px;
  }

  .content > .skeleton {
    display: block;
    margin-bottom: 16px;
  }

  h1 {
    font-size: 24px;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }

  .byline {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 16px 0 24px;
  }

  .who {
    min-width: 0;
  }

  .names {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-weight: 600;
  }

  .when {
    color: var(--muted);
    font-size: 13px;
  }

  .comments {
    padding-top: 20px;
    border-top: 1px solid var(--border);
  }

  h2 {
    margin-bottom: 8px;
    font-size: 15px;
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
    border-top: 1px solid #eceae6;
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
    font-size: 13px;
  }

  .note {
    padding: 12px 0;
    color: var(--muted);
  }

  .reply {
    flex: none;
    padding: 12px 20px;
    border-top: 1px solid var(--border);
    background: var(--surface);
  }

  .reply .error-text {
    margin-bottom: 6px;
  }

  .row {
    display: flex;
    align-items: flex-end;
    gap: 10px;
    max-width: 800px;
    margin: 0 auto;
  }

  .row textarea {
    flex: 1;
    max-height: 40vh;
    min-height: 52px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .back {
      display: inline-flex;
    }

    .bar.narrow {
      display: flex;
    }

    .content,
    .comments {
      padding: 20px 16px;
    }

    .reply {
      padding: 10px 12px;
    }
  }
</style>
