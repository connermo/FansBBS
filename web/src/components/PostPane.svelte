<script>
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import Flag from '@lucide/svelte/icons/flag'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import Share from '@lucide/svelte/icons/share-2'
  import Star from '@lucide/svelte/icons/star'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import Trash from '@lucide/svelte/icons/trash'
  import X from '@lucide/svelte/icons/x'
  import { untrack } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Select from './Select.svelte'
  import Byline from './Byline.svelte'
  import CommentSection from './CommentSection.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { forums, feed, postChanged, postRemoved, markRead, markUnread } from '../lib/feed.svelte.js'
  import { route, navigate, link, listHref, postHref } from '../lib/router.svelte.js'
  import { session, requireLogin, canModify, isStaff } from '../lib/session.svelte.js'
  import { openComposer, openReport, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const kbLabels = { pending: '知识库：入库中', indexed: '知识库：已入库', failed: '知识库：入库失败' }

  // hidden keeps the post loaded while the editor takes its place.
  let { hidden = false } = $props()

  let post = $state(null)
  let postError = $state(null)
  let confirm = $state({ open: false, busy: false, error: '' })
  let moving = $state({ open: false, forumId: null, busy: false, error: '' })
  let scroller = $state()
  let commentSection = $state()
  let menu = $state(false)

  // The posts before and after this one in the list beside it.
  const at = $derived(route.kind === 'notifications' ? -1 : feed.items.findIndex((p) => p.id === route.postId))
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
  // read. The post is refreshed in place, so that the replies under it and
  // one being written are left alone.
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
    } catch (err) {
      if (mine === generation) postError = err
    }
  }

  async function refreshViewer() {
    if (!post) return
    const mine = generation
    if (!session.user) {
      post.viewer = undefined
      return
    }
    try {
      const loaded = await api('GET', `/api/v1/posts/${post.id}`)
      if (mine !== generation) return
      post.viewer = loaded.viewer
      markRead(post)
    } catch {
      // The buttons then start from "not liked", which the server corrects.
    }
  }

  function setCommentCount(count) {
    post.comment_count = count
    postChanged({ id: post.id, comment_count: count })
  }

  function menuKey(event) {
    if (event.key === 'Escape') menu = false
  }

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

  function askDelete() {
    confirm = { open: true, busy: false, error: '' }
  }

  async function confirmDelete() {
    confirm.busy = true
    confirm.error = ''
    try {
      const removed = post
      await api('DELETE', `/api/v1/posts/${removed.id}`)
      confirm.open = false
      postRemoved(removed.id)
      toast('帖子已删除')
      navigate(listHref(), { replace: true })
    } catch (err) {
      confirm.error = err.message
    } finally {
      confirm.busy = false
    }
  }

  // Back among the unread, to come back to later. The list it was opened
  // from comes back into view.
  async function keepUnread() {
    menu = false
    try {
      await markUnread(post)
      toast('已标为未读')
      navigate(listHref())
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<svelte:window onclick={() => (menu = false)} onkeydown={menuKey} />

<section class="pane" aria-label="帖子" {hidden}>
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
            {#if session.user && post.viewer && !post.viewer.unread}
              <button role="menuitem" onclick={keepUnread}><EyeOff size={15} />标为未读</button>
            {/if}
            <button role="menuitem" onclick={() => requireLogin(() => openReport({ postId: post.id }))}><Flag size={15} />举报</button>
          </div>
        {/if}
      </div>
    </div>

    <div class="scroll" bind:this={scroller}>
      <article class="content">
        <h1>{post.title}</h1>
        <div class="byline">
          <Avatar item={post} size={24} /><Byline item={post} linked />
          <span class="when">
            <time datetime={post.created_at}>发布于 {fullTime(post.created_at)}</time>
            {#if post.updated_at !== post.created_at}
              <span title={fullTime(post.updated_at)}>· 编辑于 {relativeTime(post.updated_at)}</span>
            {/if}
            {#if canModify(post.author.id) && kbLabels[post.kb_status]}
              <span class="kb" class:failed={post.kb_status === 'failed'}>· {kbLabels[post.kb_status]}</span>
            {/if}
          </span>
          {#if post.pinned}<span class="tag"><Pin size={12} />置顶</span>{/if}
          {#if post.featured}<span class="tag featured">精华</span>{/if}
        </div>
        <Markdown source={post.body} />

        <div class="actions-row">
          <button class="like" class:on={post.viewer?.liked} aria-pressed={!!post.viewer?.liked} onclick={toggleLike}>
            <ThumbsUp size={15} />{post.viewer?.liked ? '已赞' : '赞'}
            {#if post.like_count > 0}<span class="num">{post.like_count}</span>{/if}
          </button>
          <button class="act" onclick={() => commentSection?.focusReply()}><MessageSquare size={16} />{post.comment_count} 条回复</button>
        </div>
      </article>

      {#key post.id}
        <CommentSection bind:this={commentSection} {post} {scroller} oncount={setCommentCount} />
      {/key}
    </div>
  {/if}
</section>

<Dialog bind:open={confirm.open} title="删除帖子">
  <p>确定删除这篇帖子吗？它会同时从知识库中移除。删除后无法恢复。</p>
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
    <Select bind:value={moving.forumId} options={forums.items.map((f) => ({ value: f.id, label: f.name }))} />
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

  .pane[hidden] {
    display: none;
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

  /* Starts level with the list's title in the column beside it. */
  .content {
    max-width: 740px;
    margin: 0 auto;
    padding: 4px 40px 0;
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

  .byline .tag {
    flex: none;
    margin-right: 0;
  }

  .tag.featured {
    background: #fbefd5;
    color: #7a5200;
  }

  .byline {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    margin: 12px 0 40px;
    color: var(--accent);
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.02em;
  }

  .when {
    overflow: hidden;
    color: var(--muted);
    font-size: 12px;
    font-weight: 400;
    text-overflow: ellipsis;
    white-space: nowrap;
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

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 18px 0;
    }

    h1 {
      font-size: 24px;
    }
  }
</style>
