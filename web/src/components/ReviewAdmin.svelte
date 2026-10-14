<script>
  import Byline from './Byline.svelte'
  import { api } from '../lib/api.js'
  import { loadUnread } from '../lib/feed.svelte.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // What new accounts wrote, waiting for a moderator of its forum.
  let queue = $state({ items: [], loading: true, error: null })
  let busy = $state(null)

  async function load() {
    try {
      queue.items = (await api('GET', '/api/v1/review')).items
      queue.error = null
    } catch (err) {
      queue.error = err
    } finally {
      queue.loading = false
    }
  }
  load()

  async function decide(item, action) {
    busy = `${item.kind}:${item.id}`
    try {
      await api('POST', `/api/v1/review/${item.kind}/${item.id}`, { body: { action } })
      queue.items = queue.items.filter((i) => i !== item)
      toast(action === 'approve' ? '已通过，内容已公开' : '已拒绝并删除')
      loadUnread()
    } catch (err) {
      toast(err.message)
    } finally {
      busy = null
    }
  }
</script>

<p class="muted intro">站点开启「新用户先审后发」后，信任等级为 0 的用户发的帖子和回复先在这里等待审核，通过后才公开；拒绝即删除。你只会看到自己管理的版块里的内容。</p>

{#if queue.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if queue.error}
  <p class="muted">{queue.error.message} <button class="btn small" onclick={load}>重试</button></p>
{:else if queue.items.length === 0}
  <p class="muted">没有等待审核的内容。</p>
{:else}
  <ul>
    {#each queue.items as item (`${item.kind}:${item.id}`)}
      <li>
        <div class="main">
          <div class="meta">
            <Byline {item} />
            <span>{item.kind === 'post' ? '发帖' : '回复'}</span>
            <time datetime={item.created_at} title={fullTime(item.created_at)}>{relativeTime(item.created_at)}</time>
          </div>
          <a class="title" href="/f/{item.post.forum_id}/p/{item.post.id}" onclick={link}>{item.post.title}</a>
          <p class="excerpt">{item.excerpt}</p>
        </div>
        <div class="buttons">
          <button class="btn primary small" disabled={busy !== null} onclick={() => decide(item, 'approve')}>通过</button>
          <button class="btn small" disabled={busy !== null} onclick={() => decide(item, 'reject')}>拒绝</button>
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .intro {
    margin: 0 0 12px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  .main {
    flex: 1;
    min-width: 0;
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--muted);
    font-size: 12px;
  }

  .title {
    display: block;
    margin-top: 4px;
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .excerpt {
    margin-top: 4px;
    color: var(--muted);
    font-size: 13px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .buttons {
    display: flex;
    flex: none;
    gap: 6px;
  }
</style>
