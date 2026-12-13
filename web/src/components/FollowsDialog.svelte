<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Who follows a user, or whom they follow, a page at a time.
  import Avatar from './Avatar.svelte'
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { link, userPath } from '../lib/router.svelte.js'

  // which is 'followers' or 'following'.
  let { open = $bindable(false), username, which = 'followers' } = $props()

  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let opened = ''

  $effect(() => {
    const key = open ? `${username}|${which}` : ''
    if (key === opened) return
    opened = key
    list = { items: [], cursor: '', done: false, loading: false, error: null }
    if (key) loadMore()
  })

  async function loadMore() {
    if (list.loading || list.done) return
    list.loading = true
    list.error = null
    const key = opened
    try {
      const page = await api('GET', `/api/v1/users/${encodeURIComponent(username)}/${which}`, { query: { cursor: list.cursor, limit: 30 } })
      if (key !== opened) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
      list.done = !page.next_cursor
    } catch (err) {
      list.error = err
    } finally {
      list.loading = false
    }
  }
</script>

<Dialog bind:open title={which === 'followers' ? tr('关注者') : tr('正在关注')}>
  {#if list.items.length}
    <ul>
      {#each list.items as u (u.id)}
        <li>
          <a href={userPath(u.username)} onclick={(event) => ((open = false), link(event))}>
            <Avatar user={u} size={32} />
            <span class="who">
              <strong>{u.display_name}</strong>
              <span class="muted">@{u.username}</span>
            </span>
          </a>
        </li>
      {/each}
    </ul>
  {/if}
  {#if list.loading}
    <p class="muted" aria-busy="true">{tr('加载中…')}</p>
  {:else if list.error}
    <p class="error-text">{list.error.message}</p>
    <button class="btn small" onclick={loadMore}>{tr('重试')}</button>
  {:else if list.items.length === 0}
    <p class="muted">{which === 'followers' ? tr('还没有人关注。') : tr('还没有关注任何人。')}</p>
  {:else if !list.done}
    <button class="btn small more" onclick={loadMore}>{tr('加载更多')}</button>
  {/if}
</Dialog>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  a {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 4px;
    border-radius: var(--radius);
    color: var(--text);
    text-decoration: none;
  }

  a:hover {
    background: var(--tint);
  }

  .who {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1.3;
  }

  .who .muted {
    font-size: var(--font-size-secondary, 12px);
  }

  .more {
    margin-top: 8px;
  }
</style>
