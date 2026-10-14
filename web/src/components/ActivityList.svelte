<script>
  // What a user posted and replied, newest first, on their page.
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import FileText from '@lucide/svelte/icons/file-text'
  import { api } from '../lib/api.js'
  import { route, link, postHref } from '../lib/router.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let { username, scroller } = $props()

  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })

  loadMore()

  async function loadMore() {
    if (list.loading || list.done) return
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', `/api/v1/users/${encodeURIComponent(username)}/activity`, { query: { cursor: list.cursor, limit: 30 } })
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
      list.done = !page.next_cursor
    } catch (err) {
      list.error = err
    } finally {
      list.loading = false
    }
  }

  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadMore(), { root: scroller, rootMargin: '300px' })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }
</script>

{#if list.items.length > 0}
  <ul class="activity">
    {#each list.items as item (item.kind + (item.comment_id ?? item.post.id))}
      <li>
        <a href={postHref(item.post.id)} class:current={route.postId === item.post.id} onclick={link}>
          <span class="meta">
            {#if item.kind === 'reply'}<MessageSquare size={13} />回复了{:else}<FileText size={13} />发布了{/if}
            {#if item.agent}<span class="agent">（{item.agent.name}）</span>{/if}
            <time datetime={item.created_at} title={fullTime(item.created_at)}>{relativeTime(item.created_at)}</time>
          </span>
          <span class="title">{item.post.title}</span>
          {#if item.excerpt}<span class="excerpt">{item.excerpt}</span>{/if}
        </a>
      </li>
    {/each}
  </ul>
{/if}
{#if list.loading}
  <p class="state" aria-busy="true">加载中…</p>
{:else if list.error}
  <div class="state">
    <p>{list.error.message}</p>
    <button class="btn" onclick={loadMore}>重试</button>
  </div>
{:else if list.items.length === 0}
  <div class="state"><p>还没有发过帖子或回复。</p></div>
{:else if !list.done}
  <div use:nearEnd></div>
{/if}

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  a {
    display: block;
    padding: 12px 24px;
    color: var(--text);
    text-decoration: none;
  }

  a:hover {
    background: rgb(0 0 0 / 3%);
  }

  a.current {
    background: var(--selected);
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 4px;
    color: var(--muted);
    font-size: 12px;
  }

  .meta time {
    margin-left: auto;
  }

  .title {
    display: block;
    margin-top: 2px;
    font-size: 15px;
    font-weight: 600;
  }

  .excerpt {
    display: block;
    overflow: hidden;
    color: var(--muted);
    font-size: 13px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
