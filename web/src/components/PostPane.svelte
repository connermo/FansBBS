<script>
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Flag from '@lucide/svelte/icons/flag'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import Quote from '@lucide/svelte/icons/quote'
  import Send from '@lucide/svelte/icons/send'
  import Share from '@lucide/svelte/icons/share-2'
  import Star from '@lucide/svelte/icons/star'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import Trash from '@lucide/svelte/icons/trash'
  import X from '@lucide/svelte/icons/x'
  import { untrack, tick } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Byline from './Byline.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { forums, feed, postChanged, postRemoved, markRead } from '../lib/feed.svelte.js'
  import { route, navigate, link, listHref, postHref } from '../lib/router.svelte.js'
  import { session, requireLogin, canModify, isStaff } from '../lib/session.svelte.js'
  import { openComposer, openReport, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const kbLabels = { pending: '知识库：入库中', indexed: '知识库：已入库', failed: '知识库：入库失败' }
  const newReply = () => ({ body: '', quote: null, key: crypto.randomUUID(), busy: false, error: '' })

  let post = $state(null)
  let postError = $state(null)
  let comments = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let reply = $state(newReply())
  let confirm = $state({ open: false, comment: null, busy: false, error: '' })
  let moving = $state({ open: false, forumId: null, busy: false, error: '' })
  let scroller = $state()
  let replyBox = $state()
  let commentsTop = $state()
  let replying = $state(false)
  let menu = $state(false)

  // The posts before and after this one in the list beside it.
  const at = $derived(feed.items.findIndex((p) => p.id === route.postId))
  const previous = $derived(at > 0 ? feed.items[at - 1] : null)
  const next = $derived(at >= 0 ? (feed.items[at + 1] ?? null) : null)

  // Bumped when another post is opened, so late responses for the previous
  // one are dropped.
  let generation = 0

  $effect(() => {
    const id = route.postId
    untrack(() => open(id))
  })

  // Logging in or out changes what the visitor has liked, bookmarked and
  // read. The post is refreshed in place so that a reply being written, or
  // just being sent, is left alone.
  let viewerId = session.user?.id
  $effect(() => {
    const id = session.user?.id
    if (id === viewerId) return
    viewerId = id
    untrack(refreshViewer)
  })

  async function open(id) {
    const mine = ++generation
    post = null
    postError = null
    comments = { items: [], cursor: '', done: false, loading: false, error: null }
    reply = newReply()
    menu = false
    if (id === null) return
    try {
      const loaded = await api('GET', `/api/v1/posts/${id}`)
      if (mine !== generation) return
      post = loaded
      // A link with the wrong forum still opens the post, under its real one.
      if (route.kind === 'forum' && route.forumId !== loaded.forum_id) {
        navigate(`/f/${loaded.forum_id}/p/${loaded.id}`, { replace: true })
      }
      scroller?.scrollTo(0, 0)
      markRead(post)
      loadComments()
    } catch (err) {
      if (mine === generation) postError = err
    }
  }

  async function refreshViewer() {
    if (!post) return
    const mine = generation
    if (!session.user) {
      post.viewer = undefined
      for (const comment of comments.items) comment.viewer = undefined
      return
    }
    try {
      const [loaded, page] = await Promise.all([
        api('GET', `/api/v1/posts/${post.id}`),
        api('GET', `/api/v1/posts/${post.id}/comments`, { query: { limit: 100 } }),
      ])
      if (mine !== generation) return
      post.viewer = loaded.viewer
      const liked = new Map(page.items.map((c) => [c.id, c.viewer]))
      for (const comment of comments.items) comment.viewer = liked.get(comment.id) ?? { liked: false }
      markRead(post)
    } catch {
      // The buttons then start from "not liked", which the server corrects.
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
          body: { body: reply.body, quote_id: reply.quote?.id },
          idempotencyKey: reply.key,
        })
        if (mine !== generation) return
        reply = newReply()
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

  function quote(comment) {
    reply.quote = comment
    toReplies()
  }

  function toReplies() {
    commentsTop?.scrollIntoView({ block: 'start' })
    replyBox?.focus({ preventScroll: true })
  }

  function menuKey(event) {
    if (event.key === 'Escape') menu = false
  }

  const authorName = (item) => (item.author_type === 'agent' ? (item.agent?.name ?? 'Agent') : item.author.display_name)

  function toggleLike() {
    requireLogin(async () => {
      const target = post
      const on = !target.viewer?.liked
      try {
        const result = await api(on ? 'PUT' : 'DELETE', `/api/v1/posts/${target.id}/like`)
        target.like_count = result.like_count
        target.viewer = { ...target.viewer, liked: result.liked }
        postChanged({ id: target.id, like_count: result.like_count })
      } catch (err) {
        toast(err.message)
      }
    })
  }

  function toggleBookmark() {
    requireLogin(async () => {
      const target = post
      const on = !target.viewer?.bookmarked
      try {
        await api(on ? 'PUT' : 'DELETE', `/api/v1/posts/${target.id}/bookmark`)
        target.viewer = { ...target.viewer, bookmarked: on }
        toast(on ? '已收藏' : '已取消收藏')
      } catch (err) {
        toast(err.message)
      }
    })
  }

  function likeComment(comment) {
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

  async function share() {
    // The link names the post's own forum, wherever it was opened from.
    const url = `${location.origin}/f/${post.forum_id}/p/${post.id}`
    try {
      await navigator.clipboard.writeText(url)
      toast('链接已复制')
    } catch {
      toast('复制失败，请手动复制地址栏里的链接')
    }
  }

  function edit() {
    openComposer(post, (saved) => {
      if (post?.id === saved.id) post = saved
    })
  }

  async function moderate(change, done) {
    try {
      const saved = await api('PATCH', `/api/v1/posts/${post.id}`, { body: change })
      if (post?.id === saved.id) post = saved
      postChanged(saved)
      toast(done)
      return saved
    } catch (err) {
      toast(err.message)
      return null
    }
  }

  async function move() {
    moving.busy = true
    const saved = await moderate({ forum_id: moving.forumId }, '已移动')
    moving.busy = false
    if (!saved) return
    moving.open = false
    if (route.kind === 'forum') navigate(`/f/${saved.forum_id}/p/${saved.id}`, { replace: true })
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
        if (reply.quote?.id === id) reply.quote = null
        setCommentCount(Math.max(0, post.comment_count - 1))
        confirm.open = false
      } else {
        const removed = post
        await api('DELETE', `/api/v1/posts/${removed.id}`)
        confirm.open = false
        postRemoved(removed.id)
        toast('帖子已删除')
        navigate(listHref(), { replace: true })
      }
    } catch (err) {
      confirm.error = err.message
    } finally {
      confirm.busy = false
    }
  }
</script>

<svelte:window onclick={() => (menu = false)} onkeydown={menuKey} />

<section class="pane" aria-label="帖子">
  {#if route.postId === null}
    <div class="state guide">
      <p>从左侧选择一篇帖子开始阅读。</p>
      <p class="muted">这里的帖子同时是知识库：Agent 可以经 API 和 MCP 读取、检索，也可以发帖和回复。</p>
    </div>
  {:else if postError}
    <div class="bar">
      <a class="icon-btn" href={listHref()} aria-label="返回列表" title="关闭" onclick={link}><X size={20} /></a>
    </div>
    <div class="state">
      {#if postError.status === 404}
        <p>这篇帖子不存在，或已被删除。</p>
        <a class="btn" href={listHref()} onclick={link}>返回列表</a>
      {:else}
        <p>{postError.message}</p>
        <button class="btn" onclick={() => open(route.postId)}>重试</button>
        <a class="btn plain" href={listHref()} onclick={link}>返回列表</a>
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
    {#snippet step(target, label, Icon)}
      {#if target}
        <a class="icon-btn" href={postHref(target.id)} aria-label={label} title="{label}：{target.title}" onclick={link}><Icon size={20} /></a>
      {:else}
        <span class="icon-btn" role="link" aria-label={label} aria-disabled="true"><Icon size={20} /></span>
      {/if}
    {/snippet}
    <div class="bar">
      <a class="icon-btn" href={listHref()} aria-label="返回列表" title="关闭" onclick={link}><X size={20} /></a>
      {@render step(previous, '上一篇', ChevronUp)}
      {@render step(next, '下一篇', ChevronDown)}
      <span class="spacer"></span>
      <button
        class="icon-btn"
        class:on={post.viewer?.bookmarked}
        aria-label={post.viewer?.bookmarked ? '已收藏' : '收藏'}
        title={post.viewer?.bookmarked ? '取消收藏' : '收藏'}
        aria-pressed={!!post.viewer?.bookmarked}
        onclick={toggleBookmark}
      >
        <Bookmark size={19} fill={post.viewer?.bookmarked ? 'currentColor' : 'none'} />
      </button>
      <button class="icon-btn" aria-label="分享" title="复制链接" onclick={share}><Share size={19} /></button>
      <div class="more">
        <button
          class="icon-btn"
          aria-label="更多操作"
          title="更多操作"
          aria-haspopup="menu"
          aria-expanded={menu}
          onclick={(event) => {
            event.stopPropagation()
            menu = !menu
          }}
        >
          <Ellipsis size={20} />
        </button>
        {#if menu}
          <div class="menu" role="menu">
            {#if canModify(post.author.id)}
              {#if isStaff()}
                <button role="menuitem" onclick={() => moderate({ pinned: !post.pinned }, post.pinned ? '已取消置顶' : '已置顶')}>
                  <Pin size={15} />{post.pinned ? '取消置顶' : '置顶'}
                </button>
                <button role="menuitem" onclick={() => moderate({ featured: !post.featured }, post.featured ? '已取消精华' : '已设为精华')}>
                  <Star size={15} />{post.featured ? '取消精华' : '加精'}
                </button>
                <button role="menuitem" onclick={() => (moving = { open: true, forumId: post.forum_id, busy: false, error: '' })}>
                  <FolderInput size={15} />移动
                </button>
              {/if}
              <button role="menuitem" onclick={edit}><Pencil size={15} />编辑</button>
              <button role="menuitem" class="danger" onclick={() => askDelete()}><Trash size={15} />删除</button>
            {/if}
            <button role="menuitem" onclick={() => requireLogin(() => openReport({ postId: post.id }))}><Flag size={15} />举报</button>
          </div>
        {/if}
      </div>
    </div>

    <div class="scroll" bind:this={scroller}>
      <article class="content">
        <p class="dateline">
          {#if post.pinned}<span class="tag"><Pin size={12} />置顶</span>{/if}
          {#if post.featured}<span class="tag featured">精华</span>{/if}
          <time datetime={post.created_at}>发布于 {fullTime(post.created_at)}</time>
          {#if post.updated_at !== post.created_at}
            <span title={fullTime(post.updated_at)}>· 编辑于 {relativeTime(post.updated_at)}</span>
          {/if}
          {#if canModify(post.author.id) && kbLabels[post.kb_status]}
            <span class="kb" class:failed={post.kb_status === 'failed'}>· {kbLabels[post.kb_status]}</span>
          {/if}
        </p>
        <h1>{post.title}</h1>
        <div class="byline"><Byline item={post} detailed linked /></div>
        <Markdown source={post.body} />

        <div class="actions-row">
          <button class="like" class:on={post.viewer?.liked} aria-pressed={!!post.viewer?.liked} onclick={toggleLike}>
            <ThumbsUp size={15} />{post.viewer?.liked ? '已赞' : '赞'}
            {#if post.like_count > 0}<span class="num">{post.like_count}</span>{/if}
          </button>
          <button class="act" onclick={toReplies}><MessageSquare size={16} />{post.comment_count} 条回复</button>
        </div>
      </article>

      <section class="comments" aria-label="回复" bind:this={commentsTop}>
        <h2>{post.comment_count} 条回复</h2>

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
              <span>引用 <strong>{authorName(reply.quote)}</strong>：{reply.quote.body.slice(0, 60)}</span>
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

        <ol>
          {#each comments.items as comment (comment.id)}
            <li>
              <Avatar item={comment} size={32} />
              <div class="comment">
                <div class="head">
                  <span class="names"><Byline item={comment} detailed linked /></span>
                  <time datetime={comment.created_at} title={fullTime(comment.created_at)}>{relativeTime(comment.created_at)}</time>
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
                <Markdown source={comment.body} />
                <div class="comment-actions">
                  <button class="text" class:on={comment.viewer?.liked} aria-pressed={!!comment.viewer?.liked} onclick={() => likeComment(comment)}>
                    <ThumbsUp size={13} />{comment.viewer?.liked ? '已赞' : '赞'}{comment.like_count > 0 ? ` ${comment.like_count}` : ''}
                  </button>
                  <button class="text" onclick={() => quote(comment)}><Quote size={13} />引用</button>
                  <button class="text" onclick={() => requireLogin(() => openReport({ commentId: comment.id }))}><Flag size={13} />举报</button>
                  {#if canModify(comment.author.id)}
                    <button class="text" onclick={() => askDelete(comment)}><Trash size={13} />删除</button>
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
    </div>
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

<Dialog bind:open={moving.open} title="移动帖子">
  <label class="field">
    <span>移动到版块</span>
    <select class="input" bind:value={moving.forumId}>
      {#each forums.items as forum (forum.id)}
        <option value={forum.id}>{forum.name}</option>
      {/each}
    </select>
  </label>
  <div class="actions">
    <button class="btn" onclick={() => (moving.open = false)}>取消</button>
    <button class="btn primary" disabled={moving.busy || moving.forumId === post?.forum_id} onclick={move}>
      {moving.busy ? '移动中…' : '移动'}
    </button>
  </div>
</Dialog>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }

  .guide {
    max-width: 420px;
    margin: 18vh auto 0;
  }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 12px;
  }

  .spacer {
    flex: 1;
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
    max-width: 740px;
    margin: 0 auto;
    padding: 36px 40px 28px;
  }

  /* Starts level with the list's title in the column beside it. */
  .content {
    padding-top: 4px;
    padding-bottom: 0;
  }

  .content :global(.markdown) {
    color: #46464a;
    font-size: 17px;
    line-height: 1.8;
  }

  .content > .skeleton {
    display: block;
    margin-bottom: 16px;
  }

  .dateline {
    margin-bottom: 8px;
    line-height: 1.2;
    color: var(--muted);
    font-size: 12px;
    letter-spacing: 0.04em;
  }

  h1 {
    font-size: 32px;
    font-weight: 800;
    letter-spacing: -0.015em;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }

  .tag {
    display: inline-block;
    margin-right: 4px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0;
    line-height: 18px;
  }

  .tag :global(svg) {
    margin-right: 2px;
    vertical-align: -1.5px;
  }

  .tag.featured {
    background: #fbefd5;
    color: #7a5200;
  }

  .byline {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    margin: 10px 0 40px;
    color: var(--accent);
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.02em;
  }

  .names {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-weight: 600;
  }

  .actions-row {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 36px;
    padding: 10px 0 24px;
  }

  .like,
  .act {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 6px;
    height: 34px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--radius);
    background: none;
    color: var(--muted);
    cursor: pointer;
    white-space: nowrap;
  }

  .act:hover {
    background: rgb(0 0 0 / 5%);
    color: var(--text);
  }

  .like {
    margin-right: 6px;
    padding: 0 14px;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-weight: 600;
  }

  .like:hover {
    background: #d3e7dc;
  }

  .like.on {
    background: var(--accent);
    color: #fff;
  }

  .more {
    position: relative;
  }

  .menu {
    position: absolute;
    z-index: 5;
    top: calc(100% + 4px);
    right: 0;
    min-width: 148px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: 0 8px 24px rgb(0 0 0 / 14%);
  }

  .menu button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 7px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    cursor: pointer;
    text-align: left;
    white-space: nowrap;
  }

  .menu button:hover {
    background: rgb(0 0 0 / 6%);
  }

  .menu .danger {
    color: var(--danger);
  }

  .comments {
    padding-top: 24px;
    border-top: 1px solid var(--border);
  }

  h2 {
    margin-bottom: 12px;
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
    font-size: 13px;
  }

  .quoted {
    margin: 2px 0 8px;
    padding: 6px 12px;
    overflow: hidden;
    border-left: 3px solid var(--border);
    border-radius: 0 6px 6px 0;
    background: var(--tint);
    color: var(--muted);
    font-size: 13px;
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
    font-size: 13px;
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
    font-size: 13px;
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
    font-size: 13px;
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
    .content,
    .comments {
      padding: 16px 18px 20px;
    }

    .content {
      padding-top: 4px;
      padding-bottom: 0;
    }

    h1 {
      font-size: 24px;
    }
  }
</style>
