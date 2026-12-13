<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { todoInbox } from '../lib/todos.svelte.js'
  import TodoNotices from './TodoNotices.svelte'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Menu from '@lucide/svelte/icons/menu'
  import { untrack } from 'svelte'
  import Byline from './Byline.svelte'
  import { api } from '../lib/api.js'
  import { unread } from '../lib/feed.svelte.js'
  import { route, link, postHref } from '../lib/router.svelte.js'
  import { session, openAuth } from '../lib/session.svelte.js'
  import { ui, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // What happened to the visitor's posts and comments, and in what they
  // follow. It takes the post list's place; choosing one opens its post
  // beside it.
  const what = (item) =>
    ({
      reply: tr('回复了你的帖子'),
      quote: tr('引用了你的回复'),
      mention: item.comment_id ? tr('在回复中提到了你') : tr('在帖子中提到了你'),
      like: item.comment_id ? tr('赞了你的回复') : tr('赞了你的帖子'),
      watching: tr('回复了你关注的帖子'),
      new_post: tr('在你关注的版块发了新帖'),
      following: tr('发了新帖'),
    })[item.kind] ?? tr('有新动态')

  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let scroller = $state()
  let generation = 0

  $effect(() => {
    const id = session.user?.id
    untrack(() => {
      generation++
      list = { items: [], cursor: '', done: false, loading: false, error: null }
      if (id) loadMore()
    })
  })

  async function loadMore() {
    if (list.loading || list.done) return
    const mine = generation
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/me/notifications', { query: { cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
      list.done = !page.next_cursor
      unread.notifications = page.unread_count
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadMore(), {
      root: scroller,
      rootMargin: '300px',
    })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }

  // Opening the post reads every notification about it, here as on the server.
  function opened(item) {
    for (const other of list.items) {
      if (other.post_id === item.post_id && !other.read) {
        other.read = true
        unread.notifications = Math.max(0, unread.notifications - 1)
      }
    }
    api('POST', '/api/v1/me/notifications/read', {
      body: { ids: list.items.filter((n) => n.post_id === item.post_id).map((n) => n.id) },
    }).catch(() => {
      // They show as unread again on the next load.
    })
  }

  const notificationCount = $derived(unread.notifications + todoInbox.items.filter((n) => !n.read).length)

  async function readAll() {
    try {
      await Promise.all([api('POST', '/api/v1/me/notifications/read', { body: {} }), ...[...new Set(todoInbox.items.filter((n) => !n.read).map((n) => n.todo_id))].map((id) => api('POST', `/api/v1/todos/${id}/read`))])
      for (const item of todoInbox.items) item.read = true
      for (const item of list.items) item.read = true
      unread.notifications = 0
      toast(tr('已全部标为已读'))
    } catch (err) {
      toast(err.message)
    }
  }
  const loadingIndicator = delayedLoading(() => list.loading, () => session.user?.id)
</script>

<section class="column" aria-label={tr('通知')}>
  <header>
    <button class="icon-btn drawer" onclick={() => (ui.drawer = true)} aria-label={tr('打开版块列表')}><Menu size={19} /></button>
    <span class="spacer"></span>
    {#if notificationCount > 0}
      <button class="icon-btn" aria-label={tr('全部标为已读')} title={tr('全部标为已读')} onclick={readAll}><CircleCheck size={19} /></button>
    {/if}
  </header>

  <TodoNotices />
  <div class="heading">
    <h1>{tr('通知')}</h1>
    <p>{notificationCount > 0 ? tr('{0} 条未读', notificationCount) : tr('回复你的帖子、引用你的回复')}</p>
  </div>

  <div class="list" bind:this={scroller}>
    {#if !session.user}
      <div class="state">
        <p>{tr('登录后可以查看通知。')}</p>
        <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
      </div>
    {:else}
      {#if list.items.length > 0}
        <ul>
          {#each list.items as item (item.id)}
            <li>
              <a
                href={postHref(item.post_id)}
                class:current={route.postId === item.post_id}
                class:unread={!item.read}
                onclick={(event) => {
                  opened(item)
                  link(event)
                }}
              >
                <span class="meta">
                  <span class="author"><Byline {item} /></span>
                  <time datetime={item.created_at} title={fullTime(item.created_at)}>{relativeTime(item.created_at)}</time>
                </span>
                <span class="what">
                  {what(item)}
                  <span class="title">{item.title}</span>
                </span>
                <span class="excerpt">{item.excerpt}</span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}

      {#if list.loading}
        {#if loadingIndicator.visible}
          <div aria-busy="true" aria-label={tr('加载中')}>
            {#each { length: list.items.length ? 2 : 6 } as _}
              <div class="placeholder">
                <span class="skeleton" style:width="40%" style:height="12px"></span>
                <span class="skeleton" style:width="82%" style:height="15px"></span>
              </div>
            {/each}
          </div>
        {/if}
      {:else if list.error}
        <div class="state">
          <p>{list.error.message}</p>
          <button class="btn" onclick={loadMore}>{tr('重试')}</button>
        </div>
      {:else if list.items.length === 0}
        <div class="state"><p>{tr('还没有通知。有人回复、引用、提到你或赞了你的内容，以及你关注的帖子和版块有新动态时，会出现在这里。')}</p></div>
      {:else if !list.done}
        <div use:nearEnd></div>
      {/if}
    {/if}
  </div>
</section>

<style>
  .column {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 5px 0 12px;
  }

  .spacer {
    flex: 1;
  }

  .drawer {
    display: none;
    margin-left: -6px;
  }

  .heading {
    flex: none;
    padding: 4px 24px 12px;
  }

  h1 {
    font-size: 21px;
    font-weight: 800;
    letter-spacing: -0.01em;
    line-height: 1.15;
  }

  .heading p {
    margin-top: 3px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  /* The same full-width rows and etched line as the post list. */
  li + li {
    border-top: 1px solid var(--row-border);
    box-shadow: inset 0 1px 0 var(--row-highlight);
  }

  li a {
    display: block;
    padding: 14px 24px 15px;
    color: var(--muted);
    text-decoration: none;
  }

  li a:hover {
    background: var(--subtle);
  }

  li a.current {
    background: var(--selected);
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 3px;
    font-size: var(--font-size-caption, 11px);
  }

  .author {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  time {
    flex: none;
  }

  .what {
    display: block;
    overflow: hidden;
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .unread .title {
    font-weight: 600;
  }


  .excerpt {
    display: block;
    margin-top: 3px;
    overflow: hidden;
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .placeholder {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 24px;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }
</style>
