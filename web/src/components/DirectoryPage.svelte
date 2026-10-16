<script>
  // Everyone on the site, ranked by what they did over a period.
  import { untrack } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Page from './Page.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link, userPath } from '../lib/router.svelte.js'
  import { periods } from '../lib/feed.svelte.js'

  const orders = [
    { value: 'likes_received', label: '获赞最多' },
    { value: 'posts', label: '发帖最多' },
    { value: 'replies', label: '回复最多' },
    { value: 'likes_given', label: '点赞最多' },
  ]
  const columns = [
    ['posts', '发帖'],
    ['replies', '回复'],
    ['likes_received', '获赞'],
    ['likes_given', '点赞'],
  ]

  let order = $state('likes_received')
  let period = $state('all')
  let query = $state('')
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0

  // Changing the order or period starts over; the search waits for Enter.
  $effect(() => {
    order, period
    untrack(() => load(true))
  })

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    try {
      const page = await api('GET', '/api/v1/directory', { query: { order, period, q: query.trim(), cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }
</script>

<Page title="用户">
  <form
    class="tools"
    role="search"
    onsubmit={(event) => {
      event.preventDefault()
      load(true)
    }}
  >
    <input class="input" type="search" placeholder="按用户名或昵称搜索" aria-label="搜索用户" bind:value={query} />
    <span class="pick"><Select label="排序" bind:value={order} options={orders} /></span>
    <span class="pick"><Select label="时间" bind:value={period} options={periods.map(([value, label]) => ({ value, label }))} /></span>
  </form>

  <table>
    <thead>
      <tr>
        <th>用户</th>
        {#each columns as [key, label]}<th class="num" class:sorted={order === key}>{label}</th>{/each}
      </tr>
    </thead>
    <tbody>
      {#each list.items as user, i (user.id)}
        <tr>
          <td>
            <a href={userPath(user.username)} onclick={link}>
              <span class="rank">{i + 1}</span>
              <Avatar {user} size={28} />
              <span class="names"><strong>{user.display_name}</strong><span class="muted">@{user.username}</span></span>
            </a>
          </td>
          {#each columns as [key]}<td class="num" class:sorted={order === key}>{user[key]}</td>{/each}
        </tr>
      {/each}
    </tbody>
  </table>
  {#if list.loading}
    <p class="muted" aria-busy="true">加载中…</p>
  {:else if list.error}
    <p class="muted">{list.error.message} <button class="btn small" onclick={() => load(false)}>重试</button></p>
  {:else if list.items.length === 0}
    <p class="muted">没有找到用户。</p>
  {:else if list.cursor}
    <button class="btn more" onclick={() => load(false)}>加载更多</button>
  {/if}
</Page>

<style>
  .tools {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 16px;
  }

  .tools .input {
    flex: 1;
    min-width: 200px;
    max-width: 320px;
  }

  .pick {
    width: 120px;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }

  th {
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
    text-align: left;
  }

  td {
    padding: 8px;
    border-bottom: 1px solid var(--border);
  }

  .num {
    width: 64px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .sorted {
    color: var(--text);
    font-weight: 700;
  }

  td a {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--text);
    text-decoration: none;
  }

  td a:hover strong {
    text-decoration: underline;
  }

  .rank {
    width: 22px;
    color: var(--muted);
    font-size: 11px;
    text-align: right;
  }

  .names {
    display: flex;
    flex-direction: column;
    line-height: 1.3;
  }

  .names .muted {
    font-size: 11px;
  }

  .more {
    margin-top: 12px;
  }
</style>
