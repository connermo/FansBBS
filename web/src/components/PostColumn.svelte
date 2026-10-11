<script>
  import { untrack } from 'svelte'
  import Byline from './Byline.svelte'
  import { forums, feed, loadFeed, loadMore } from '../lib/feed.svelte.js'
  import { route, link, postPath } from '../lib/router.svelte.js'
  import { requireLogin } from '../lib/session.svelte.js'
  import { ui, openComposer } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let scroller = $state()

  const forum = $derived(forums.items.find((f) => f.id === route.forumId))
  const title = $derived(route.forumId === null ? '所有帖子' : (forum?.name ?? '版块'))
  const missing = $derived(feed.error?.status === 404)

  $effect(() => {
    const forumId = route.forumId
    untrack(() => {
      if (feed.forumId !== forumId) {
        loadFeed(forumId)
        scroller?.scrollTo(0, 0)
      }
    })
  })

  // Loads the next page when the end of the list scrolls into view.
  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadMore(), {
      root: scroller,
      rootMargin: '300px',
    })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }
</script>

<section class="column" aria-label="帖子列表">
  <header>
    <button class="btn plain small drawer" onclick={() => (ui.drawer = true)} aria-label="打开版块列表">☰</button>
    <h1 title={forum?.description}>{title}</h1>
    <button class="btn primary small" onclick={() => requireLogin(() => openComposer())}>发帖</button>
  </header>

  <div class="list" bind:this={scroller}>
    {#if missing}
      <div class="state"><p>这个版块不存在。</p><a class="btn" href="/" onclick={link}>查看所有帖子</a></div>
    {:else}
      {#if feed.items.length > 0}
        <ul>
          {#each feed.items as post (post.id)}
            <li>
              <a
                href={postPath(route.forumId, post.id)}
                class:current={route.postId === post.id}
                aria-current={route.postId === post.id ? 'page' : undefined}
                onclick={link}
              >
                <span class="title">{post.title}</span>
                <span class="meta">
                  <span class="author"><Byline item={post} /></span>
                  {#if post.comment_count > 0}
                    <span class="count" title="{post.comment_count} 条回复">{post.comment_count} 回复</span>
                  {/if}
                  <time datetime={post.created_at} title={fullTime(post.created_at)}>{relativeTime(post.created_at)}</time>
                </span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}

      {#if feed.loading}
        <div aria-busy="true" aria-label="加载中">
          {#each { length: feed.items.length ? 2 : 8 } as _}
            <div class="placeholder">
              <span class="skeleton" style:width="82%" style:height="15px"></span>
              <span class="skeleton" style:width="40%" style:height="12px"></span>
            </div>
          {/each}
        </div>
      {:else if feed.error}
        <div class="state">
          <p>{feed.error.message}</p>
          <button class="btn" onclick={loadMore}>重试</button>
        </div>
      {:else if feed.items.length === 0}
        <div class="state">
          <p>这里还没有帖子。</p>
          <button class="btn primary" onclick={() => requireLogin(() => openComposer())}>发第一帖</button>
        </div>
      {:else if !feed.done}
        <div use:nearEnd></div>
      {:else if feed.items.length > 15}
        <p class="end">没有更多了</p>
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
    gap: 8px;
    height: 56px;
    padding: 0 12px 0 16px;
    border-bottom: 1px solid var(--border);
  }

  h1 {
    flex: 1;
    overflow: hidden;
    font-size: 16px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .drawer {
    display: none;
    margin-left: -8px;
    font-size: 16px;
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  ul {
    margin: 0;
    padding: 6px 8px 0;
    list-style: none;
  }

  li a {
    display: block;
    padding: 10px;
    border-radius: var(--radius);
    color: var(--text);
    text-decoration: none;
  }

  li a:hover {
    background: rgb(0 0 0 / 4%);
  }

  li a.current {
    background: var(--surface);
    box-shadow: inset 3px 0 var(--accent);
  }

  .title {
    display: -webkit-box;
    overflow: hidden;
    font-weight: 600;
    line-height: 1.45;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 6px;
    color: var(--muted);
    font-size: 13px;
  }

  .author {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .count,
  time {
    flex: none;
  }

  .placeholder {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 18px;
  }

  .end {
    padding: 16px;
    color: var(--muted);
    font-size: 13px;
    text-align: center;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }
</style>
