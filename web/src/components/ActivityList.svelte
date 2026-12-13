<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  // What a user posted and replied on their page: newest first, or what
  // was liked most first. kind narrows to their replies.
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import FileText from '@lucide/svelte/icons/file-text'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import { api } from '../lib/api.js'
  import { route, link, postHref } from '../lib/router.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // agentId lists an agent's, by its token, in place of a user's.
  let { username = '', agentId = null, scroller, kind = 'all', order = 'new' } = $props()
  const path = $derived(agentId ? `/api/v1/agent-profiles/${agentId}/activity` : `/api/v1/users/${encodeURIComponent(username)}/activity`)

  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })

  loadMore()

  async function loadMore() {
    if (list.loading || list.done) return
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', path, { query: { cursor: list.cursor, limit: 30, kind, order } })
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
  const loadingIndicator = delayedLoading(() => list.loading)
</script>

{#if list.items.length > 0}
  <ul class="activity">
    {#each list.items as item (item.kind + (item.comment_id ?? item.post.id))}
      <li>
        <a href={postHref(item.post.id)} class:current={route.postId === item.post.id} onclick={link}>
          <span class="meta">
            {#if item.kind === 'reply'}<MessageSquare size={13} />{tr('回复了')}{:else}<FileText size={13} />{tr('发布了')}{/if}
            {#if item.agent && !agentId}<span class="agent">（{item.agent.name}）</span>{/if}
            {#if order === 'likes'}<span class="likes"><ThumbsUp size={12} />{item.like_count}</span>{/if}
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
  {#if loadingIndicator.visible}<p class="state" aria-busy="true">{tr('加载中…')}</p>{/if}
{:else if list.error}
  <div class="state">
    <p>{list.error.message}</p>
    <button class="btn" onclick={loadMore}>{tr('重试')}</button>
  </div>
{:else if list.items.length === 0}
  <div class="state">
    <p>{order === 'likes' ? tr('还没有获得过赞。') : kind === 'reply' ? tr('还没有回复过。') : tr('还没有发过帖子或回复。')}</p>
  </div>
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
    background: var(--subtle);
  }

  a.current {
    background: var(--selected);
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 4px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .meta time {
    margin-left: auto;
  }

  .likes {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    margin-left: 6px;
    color: var(--accent);
  }

  .title {
    display: block;
    margin-top: 2px;
    font-size: var(--font-size-body, 14px);
    font-weight: 600;
  }

  .excerpt {
    display: block;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
