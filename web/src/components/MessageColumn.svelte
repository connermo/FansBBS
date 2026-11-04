<script>
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import Menu from '@lucide/svelte/icons/menu'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import Users from '@lucide/svelte/icons/users'
  import { untrack } from 'svelte'
  import { api } from '../lib/api.js'
  import { unread } from '../lib/feed.svelte.js'
  import { route, link } from '../lib/router.svelte.js'
  import { session, openAuth } from '../lib/session.svelte.js'
  import { ui, openMessage, messages } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // The visitor's private conversations, in the post list's place; one
  // opens beside the list.
  let started = $state(false)
  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  let scroller = $state()
  let generation = 0

  // Loaded again for another visitor, another box, or when a conversation
  // changes elsewhere.
  $effect(() => {
    const id = session.user?.id
    started, messages.version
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
      const page = await api('GET', '/api/v1/messages', { query: { cursor: list.cursor, limit: 30, started: started || undefined } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
      list.done = !page.next_cursor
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

  // Everyone in it but the visitor.
  function others(conv) {
    const names = conv.users.filter((u) => u.id !== session.user?.id).map((u) => u.display_name)
    return [...names, ...conv.groups.map((g) => g.name + '（群组）')].join('、') || '只有你自己'
  }
  const loadingIndicator = delayedLoading(() => list.loading, () => `${session.user?.id}:${started}`)
</script>

<section class="column" aria-label="私信">
  <header>
    <button class="icon-btn drawer" onclick={() => (ui.drawer = true)} aria-label="打开版块列表"><Menu size={19} /></button>
    <span class="spacer"></span>
    {#if session.user}
      <button class="icon-btn" aria-label="写私信" title="写私信" onclick={() => openMessage()}><SquarePen size={19} /></button>
    {/if}
  </header>

  <div class="heading">
    <h1>私信</h1>
    <p>{unread.messages > 0 ? `${unread.messages} 个对话有未读消息` : '只有参与对话的人能看到，不会进入知识库'}</p>
    {#if session.user}
      <div class="boxes" role="tablist" aria-label="私信箱">
        <button role="tab" aria-selected={!started} class:current={!started} onclick={() => (started = false)}>全部</button>
        <button role="tab" aria-selected={started} class:current={started} onclick={() => (started = true)}>我发起的</button>
      </div>
    {/if}
  </div>

  <div class="list" bind:this={scroller}>
    {#if !session.user}
      <div class="state">
        <p>登录后可以收发私信。</p>
        <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
      </div>
    {:else}
      {#if list.items.length > 0}
        <ul>
          {#each list.items as conv (conv.id)}
            <li>
              <a
                href="/messages/{conv.id}"
                class:current={route.conversationId === conv.id}
                class:unread={conv.unread_count > 0}
                onclick={(event) => {
                  if (conv.unread_count > 0) {
                    conv.unread_count = 0
                    unread.messages = Math.max(0, unread.messages - 1)
                  }
                  link(event)
                }}
              >
                <span class="meta">
                  <span class="who">{#if conv.groups.length}<Users size={13} />{/if}{others(conv)}</span>
                  <time datetime={conv.last_message_at} title={fullTime(conv.last_message_at)}>{relativeTime(conv.last_message_at)}</time>
                </span>
                <span class="title">
                  {conv.title}
                  {#if conv.unread_count > 0}<span class="count" aria-label="{conv.unread_count} 条未读">{conv.unread_count}</span>{/if}
                </span>
                {#if conv.last_message}
                  <span class="excerpt">{conv.last_message.author.display_name}：{conv.last_message.excerpt}</span>
                {/if}
              </a>
            </li>
          {/each}
        </ul>
      {/if}

      {#if list.loading}
        {#if loadingIndicator.visible}
          <div aria-busy="true" aria-label="加载中">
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
          <button class="btn" onclick={loadMore}>重试</button>
        </div>
      {:else if list.items.length === 0}
        <div class="state">
          <p>{started ? '你还没有发起过私信。' : '还没有私信。'}</p>
          <button class="btn" onclick={() => openMessage()}>写私信</button>
        </div>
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

  .boxes {
    display: flex;
    gap: 4px;
    margin-top: 10px;
  }

  .boxes button {
    padding: 3px 10px;
    border: 0;
    border-radius: 999px;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: var(--font-size-secondary, 12px);
    cursor: pointer;
  }

  .boxes button.current {
    background: var(--selected);
    color: var(--text);
    font-weight: 600;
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

  .who {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 4px;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .title {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--text);
    font-size: var(--font-size-body, 14px);
    line-height: 1.4;
  }

  .unread .title {
    font-weight: 700;
  }

  .count {
    min-width: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--accent-fill);
    color: #fff;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 20px;
    text-align: center;
  }

  .excerpt {
    display: block;
    margin-top: 2px;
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
