<script>
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import Menu from '@lucide/svelte/icons/menu'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import Globe from '@lucide/svelte/icons/globe'
  import { untrack, tick, onDestroy } from 'svelte'
  import AgentAvatar from './AgentAvatar.svelte'
  import { api } from '../lib/api.js'
  import { loadUnread } from '../lib/feed.svelte.js'
  import { agentMemory } from '../lib/agentMemory.js'
  import { agents, agentStatus, agentIndicator, loadUsage, loadSiteModels, plainText, tokenWords } from '../lib/agents.svelte.js'
  import { route, link, navigate } from '../lib/router.svelte.js'
  import { session, openAuth, isAdmin } from '../lib/session.svelte.js'
  import { ui } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // The visitor's agents and those they talked to; or everyone's public
  // ones, to find one; or, for administrators, the site's own. One opens
  // beside the list to talk to.
  const tabKey = 'fansbbs.agents.tab'
  let tab = $state(['public', 'site'].includes(sessionStorage.getItem(tabKey)) ? sessionStorage.getItem(tabKey) : 'mine')
  $effect(() => {
    if (tab === 'site' && session.user && !isAdmin()) tab = 'mine'
  })
  let q = $state('')
  let list = $state({ items: [], cursor: '', done: false, loading: false, error: null })
  const visibleItems = $derived(tab === 'public' || !q.trim() ? list.items : list.items.filter((agent) =>
    [agent.name, agent.description, agent.owner?.username, agent.owner?.display_name].some(value => value?.toLocaleLowerCase().includes(q.trim().toLocaleLowerCase()))))
  let scroller = $state()
  let generation = 0

  $effect(() => {
    try {
      sessionStorage.setItem(tabKey, tab)
    } catch {
      // Private windows may not keep it.
    }
  })

  // The list shown is for this: when only an agent changed, it is read
  // again in place, without placeholders.
  let shownFor = ''
  let shownUser
  function rememberList() {
    if (!shownFor || !shownUser || shownUser !== session.user?.id || list.error || (list.loading && !list.items.length)) return
    agentMemory.putList(shownFor, { items: $state.snapshot(list.items), cursor: list.cursor, done: list.done, scrollTop: scroller?.scrollTop ?? 0 })
  }
  onDestroy(() => {
    rememberList()
    generation++
  })
  $effect(() => {
    const id = session.user?.id
    tab, agents.version
    const query = tab === 'public' ? q.trim() : ''
    let timer
    untrack(() => {
      generation++
      const mine = generation
      const key = `${id}|${tab}|${query}`
      if (id && key === shownFor && !list.loading) {
        refresh(mine, query)
        loadUsage()
        return
      }
      rememberList()
      shownFor = key
      shownUser = id
      const cached = id ? agentMemory.getList(key) : null
      list = { items: cached?.items ?? [], cursor: cached?.cursor ?? '', done: cached?.done ?? false, loading: false, error: null }
      tick().then(() => { if (mine === generation && scroller) scroller.scrollTop = cached?.scrollTop ?? 0 })
      if (!id) return
      if (cached) {
        refresh(mine, query)
        loadUsage()
      } else if (query) {
        // Only search is delayed. Navigation restores cached rows at once.
        list.loading = true
        timer = setTimeout(() => {
          if (mine !== generation) return
          list.loading = false
          loadMore(query)
          loadUsage()
        }, 250)
      } else {
        loadMore(query)
        loadUsage()
      }
    })
    return () => clearTimeout(timer)
  })

  async function refresh(mine, query) {
    try {
      const page = await api('GET', '/api/v1/agents', { query: { scope: tab, q: tab === 'public' ? query : '', limit: 30 } })
      if (mine !== generation) return
      list = { items: page.items, cursor: page.next_cursor ?? '', done: !page.next_cursor, loading: false, error: null }
      rememberList()
      loadUnread()
    } catch {
      // What was shown stays.
    }
  }

  $effect(() => {
    if (session.user?.id) untrack(loadSiteModels)
  })

  async function loadMore(query = q.trim()) {
    if (list.loading || list.done) return
    const mine = generation
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/agents', { query: { scope: tab, q: tab === 'public' ? query : '', cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      loadUnread()
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
      list.done = !page.next_cursor
      rememberList()
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  $effect(() => {
    const uid = session.user?.id, scope = tab
    if (!uid) return
    const timer = setInterval(async () => {
      if (document.hidden || list.loading) return
      const mine = generation
      try {
        const page = await api('GET', '/api/v1/agents', { query: { scope, q: scope === 'public' ? q.trim() : '', limit: 30 } })
        if (mine !== generation) return
        for (const fresh of page.items) {
          const at = list.items.findIndex((a) => a.id === fresh.id)
          if (at >= 0) list.items[at] = fresh
        }
      } catch {}
    }, 15000)
    return () => clearInterval(timer)
  })

  // While an agent answers elsewhere, its line is looked at again until it
  // is done; nothing else in the list moves.
  $effect(() => {
    if (!list.items.some((a) => agentStatus(a).status === 'running') || list.loading) return
    const mine = generation
    const timer = setTimeout(async () => {
      try {
        const page = await api('GET', '/api/v1/agents', { query: { scope: tab, q: tab === 'public' ? q.trim() : '', limit: 30 } })
        if (mine !== generation) return
        loadUnread()
        for (const fresh of page.items) {
          const at = list.items.findIndex((a) => a.id === fresh.id)
          if (at >= 0) list.items[at] = fresh
        }
      } catch {
        // Tried again while it still answers.
      }
    }, 3000)
    return () => clearTimeout(timer)
  })

  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadMore(), { root: scroller, rootMargin: '300px' })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }

  const usageLine = $derived.by(() => {
    const u = agents.usage
    if (!u || u.unlimited) return ''
    if (!u.tokens_limit) return '今天没有站点模型的额度'
    const left = Math.max(0, u.tokens_limit - u.tokens_used)
    return `今日站点模型额度还剩 ${tokenWords(left)} tokens`
  })
  const publicOn = $derived(agents.site?.public ?? true)
  const loadingIndicator = delayedLoading(() => list.loading, () => `${session.user?.id}:${tab}:${q}`)
</script>

<section class="column" aria-label="Agent">
  <header>
    <button class="icon-btn drawer" onclick={() => (ui.drawer = true)} aria-label="打开版块列表"><Menu size={19} /></button>
    <span class="spacer"></span>
    {#if session.user && agents.site?.enabled !== false}
      {#if tab === 'site'}
        <a class="icon-btn" href="/agents/new-site" aria-label="新建站点 Agent" title="新建站点 Agent" onclick={link}><Plus size={19} /></a>
      {:else}
        <a class="icon-btn" href="/agents/new" aria-label="新建 Agent" title="新建 Agent" onclick={link}><Plus size={19} /></a>
      {/if}
    {/if}
  </header>

  <div class="heading">
    <h1><a href="/agents" title="Agent 概览" onclick={link}>Agent</a></h1>
    <p>{usageLine || '由站点运行的 AI 助手，可以查阅论坛内容'}</p>
    {#if session.user && (publicOn || isAdmin())}
      <div class="boxes" role="tablist" aria-label="Agent 列表">
        <button role="tab" aria-selected={tab === 'mine'} class:current={tab === 'mine'} onclick={() => (tab = 'mine')}>我的</button>
        {#if isAdmin()}
          <button role="tab" aria-selected={tab === 'site'} class:current={tab === 'site'} onclick={() => (tab = 'site')} title="站点自己的 Agent，管理员共同维护">站点</button>
        {/if}
        {#if publicOn}
          <button role="tab" aria-selected={tab === 'public'} class:current={tab === 'public'} onclick={() => (tab = 'public')}>发现</button>
        {/if}
      </div>
    {/if}
    {#if session.user}
      <label class="search">
        <Search size={14} />
        <input type="search" aria-label="搜索 Agent" placeholder={tab === 'public' ? '搜索公开的 Agent' : '搜索 Agent'} bind:value={q} onkeydown={(event) => { if (event.key === 'Enter' && !event.isComposing) event.currentTarget.blur() }} maxlength="64" />
      </label>
    {/if}
  </div>

  <div class="list" bind:this={scroller}>
    {#if !session.user}
      <div class="state">
        <p>登录后可以创建自己的 Agent，和它聊天。</p>
        <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
      </div>
    {:else}
      {#if visibleItems.length > 0}
        <ul>
          {#each visibleItems as agent (agent.id)}
            {@const mine = agent.owner.id === session.user.id || (agent.site && tab === 'site')}
            {@const st = agentStatus(agent)}
            {@const indicator = agentIndicator(agent)}
            <li>
              <a href="/agents/{agent.id}" class:current={route.agentId === agent.id} onclick={link}>
                <span class="dot {indicator.tone}" role="img" aria-label={indicator.words} title={indicator.words}></span>
                <AgentAvatar {agent} size={40} />
                <span class="text">
                  <span class="title">
                    <span class="name">{#if (!mine || tab === 'public') && !agent.site}{agent.owner.username} · {/if}{agent.name}</span>
                    {#if agent.awaiting_chats > 0}
                      <span class="pending-badge" aria-label="{agent.awaiting_chats} 个话题待确认" title="{agent.awaiting_chats} 个话题有操作等待确认">待确认 {agent.awaiting_chats > 99 ? '99+' : agent.awaiting_chats}</span>
                    {/if}
                    {#if mine && agent.visibility === 'public'}<span class="tag" title="所有人都可以和它聊天"><Globe size={11} />公开</span>{/if}
                    {#if tab === 'public'}
                      <span class="chat-users">{agent.chat_users ?? 0} 人聊过</span>
                    {:else if agent.last_at}
                      <time datetime={agent.last_at} title={fullTime(agent.last_at)}>{relativeTime(agent.last_at)}</time>
                    {/if}
                  </span>
                  {#if tab === 'site' && st.status === 'idle' && !agent.last_excerpt}
                    <span class="excerpt">{agent.settings?.forum_ids?.length ? `分管 ${agent.settings.forum_ids.length} 个版块` : '没有分管版块'}{agent.description ? ' · ' + agent.description : ''}</span>
                  {:else if tab === 'public'}
                    {#if st.status !== 'idle'}<span class="excerpt {st.tone}">{st.line}</span>
                    {:else if agent.description}<span class="desc">{agent.description}</span>{/if}
                  {:else if st.status !== 'idle'}
                    <span class="excerpt {st.tone}">{st.line}</span>
                  {:else if agent.last_excerpt || agent.description}
                    <span class="excerpt">
                      {#if agent.last_excerpt}{plainText(agent.last_excerpt)}{:else}{agent.description}{/if}
                    </span>
                  {/if}
                </span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}

      {#if list.loading}
        {#if loadingIndicator.visible}
          <div aria-busy="true" aria-label="加载中">
            {#each { length: list.items.length ? 1 : 3 } as _}
              <div class="placeholder">
                <span class="skeleton" style:width="40px" style:height="40px" style:border-radius="12px"></span>
                <span class="lines">
                  <span class="skeleton" style:width="45%" style:height="14px"></span>
                  <span class="skeleton" style:width="80%" style:height="12px"></span>
                </span>
              </div>
            {/each}
          </div>
        {/if}
      {:else if list.error}
        <div class="state">
          <p>{list.error.message}</p>
          <button class="btn" onclick={() => loadMore()}>重试</button>
        </div>
      {:else if visibleItems.length === 0}
        <div class="state">
          {#if q.trim()}
            <p>没有找到符合的 Agent。</p>
          {:else if tab === 'public'}
            <p>{q.trim() ? '没有找到符合的 Agent。' : '还没有人公开 Agent。'}</p>
          {:else if tab === 'site'}
            <p>站点 Agent 属于站点自己，以「站务」的名义发帖，在分管的版块里做版主的事，所有管理员都能维护它。</p>
            <button class="btn primary" onclick={() => navigate('/agents/new-site')}><Plus size={15} />新建站点 Agent</button>
          {:else if agents.site?.enabled === false}
            <p>本站没有开启 Agent。</p>
          {:else}
            <p>还没有 Agent。创建一个，给它起名字、写设定，它就能帮你查阅论坛、回答问题。</p>
            <button class="btn primary" onclick={() => navigate('/agents/new')}><Plus size={15} />新建 Agent</button>
            {#if publicOn}<button class="btn plain" onclick={() => (tab = 'public')}>看看别人的</button>{/if}
          {/if}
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

  h1 a {
    color: inherit;
    text-decoration: none;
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

  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 10px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
  }

  .search:focus-within {
    box-shadow: var(--focus-shadow);
  }

  .search input {
    flex: 1;
    min-width: 0;
    height: 30px;
    border: 0;
    outline: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-input, 13px);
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
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 13px 24px 14px;
    color: var(--muted);
    text-decoration: none;
  }

  li a:hover {
    background: var(--subtle);
  }

  li a.current {
    background: var(--selected);
  }

  .text {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .title {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .pending-badge {
    flex: none;
    padding: 1px 6px;
    border-radius: 9px;
    background: var(--warning-soft);
    color: var(--warning);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    white-space: nowrap;
  }

  .chat-users { margin-left: auto; flex: none; color: var(--muted); font-size: var(--font-size-caption, 11px); white-space: nowrap; }

  .name {
    overflow: hidden;
    color: var(--text);
    font-size: var(--font-size-body, 14px);
    font-weight: 650;
    line-height: 1.4;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tag {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 2px;
    padding: 0 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: var(--font-size-caption, 10.5px);
    line-height: 17px;
  }

  time {
    flex: none;
    margin-left: auto;
    font-size: var(--font-size-caption, 11px);
  }

  .dot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--muted);
    margin-top: 17px;
    margin-right: -5px;
  }

  .dot.idle { visibility: hidden; }
  .dot.unread { background: #22a06b; }

  .busy {
    color: var(--info);
  }

  .dot.busy {
    background: #3b82f6;
    animation: pulse 1.2s ease-in-out infinite;
  }

  .wait {
    color: var(--warning);
  }

  .dot.wait {
    background: #d69e2e;
  }

  .bad {
    color: var(--danger);
  }

  .dot.bad {
    background: var(--danger);
  }

  .dot.off {
    background: var(--muted);
  }

  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .dot.busy {
      animation: none;
    }
  }

  .excerpt,
  .by {
    overflow: hidden;
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .desc {
    display: -webkit-box;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12.5px);
    line-height: 1.5;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .placeholder {
    display: flex;
    gap: 12px;
    padding: 13px 24px;
  }

  .lines {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 8px;
    padding-top: 4px;
  }

  .state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    padding: 40px 28px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.6;
    text-align: center;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  @media (max-width: 767px) {
    .heading { padding-left: 16px; padding-right: 16px; }
    .heading p { font-size: var(--font-size-secondary, 13px); line-height: 1.5; }
    .boxes button { min-height: 36px; padding: 6px 12px; font-size: var(--font-size-body, 14px); }
    .search input { height: 36px; font-size: var(--font-size-input, 16px); }
    li a { padding-left: 16px; padding-right: 16px; }
    .name { font-size: var(--font-size-body, 16px); }
    .excerpt, .by, .desc { font-size: var(--font-size-secondary, 14px); line-height: 1.5; }
    time, .chat-users, .pending-badge { font-size: var(--font-size-label, 12px); }
    .tag { font-size: var(--font-size-caption, 11px); }
    .placeholder { padding-left: 16px; padding-right: 16px; }
    .state { font-size: var(--font-size-body, 14px); }
  }
</style>
