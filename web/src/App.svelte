<script>
  import { tr } from './lib/i18n.svelte.js'
  import { todoView } from './lib/todos.svelte.js'
  import { tick, untrack } from 'svelte'
  import AuthDialog from './components/AuthDialog.svelte'
  import ComposerLoading from './components/ComposerLoading.svelte'
  import defaultWordmark from './assets/wordmark.png'
  import defaultWordmark2x from './assets/wordmark@2x.png'
  import EmailBanner from './components/EmailBanner.svelte'
  import NoticeBanner from './components/NoticeBanner.svelte'
  import { loadForums, loadUnread, loadWatches, clearUnread } from './lib/feed.svelte.js'
  import { route, link, navigate, nav } from './lib/router.svelte.js'
  import { session, restoreSession, openAuth } from './lib/session.svelte.js'
  import { loadSite, site } from './lib/site.svelte.js'
  import { delayedLoading } from './lib/delayedLoading.svelte.js'
  import { ui, composer, reporting, messaging, viewer, suspendComposer, dismissToast, placeSide } from './lib/ui.svelte.js'

  const connecting = delayedLoading(() => !site.loaded)

  // Navigation puts the editor away after saving either kind of draft.
  $effect(() => {
    nav.navigation, route.page, route.kind, route.forumId, route.postId, route.username, route.tag, route.q, route.conversationId, route.agentId
    untrack(suspendComposer)
  })

  // Preserve the reader's chosen forum column state on every page.
  $effect(() => {
    route.page
    untrack(placeSide)
  })

  let PostListComponent = $state(), TodoPageComponent = $state()
  $effect(() => {
    if (route.page !== 'todos' && !(route.page === 'forum' && route.kind === 'forum')) return
    import('./components/PostColumn.svelte').then((m) => PostListComponent = m.default).catch(() => {})
    import('./components/TodoPage.svelte').then((m) => TodoPageComponent = m.default).catch(() => {})
  })

  // The admin pages are for a few people; their code is fetched when one
  // of them first goes there, not with the page everyone opens.
  let adminModule = $state()
  $effect(() => {
    if (route.page === 'admin') adminModule ??= import('./components/AdminPage.svelte')
  })

  restoreSession().then(() => {
    // Those signed in are likely to write: the editor is fetched while the
    // page is idle, so that it is there even if the site is updated before
    // they open it.
    if (session.user) (window.requestIdleCallback ?? setTimeout)(() => {
      import('./components/Composer.svelte').catch(() => {})
      import('./components/RichEditor.svelte').catch(() => {})
    })
  })
  loadSite()

  // The window is named after the site, as the administrators named it.
  $effect(() => {
    document.title = site.name || 'FansBBS'
  })

  // An invite link opens registration with its code, over the front page.
  $effect(() => {
    if (route.page !== 'register') return
    const invite = route.token
    untrack(() => {
      navigate('/', { replace: true })
      if (!session.user) openAuth('register', null, invite)
    })
  })

  // Column widths, dragged at the dividers and kept for the next visit.
  const defaults = { side: 220, list: 350 }
  const limits = { side: [180, 360], list: [280, 640] }
  // What the post pane always keeps for itself.
  const paneMin = 360
  // The forum column shrunk to its icons.
  const sideCollapsed = 60
  const sideWidth = $derived(ui.sideCollapsed ? sideCollapsed : widths.side)

  function storedWidths(key) {
    try {
      const stored = JSON.parse(localStorage.getItem(key))
      return { side: fit('side', stored.side), list: fit('list', stored.list) }
    } catch {
      return { ...defaults }
    }
  }

  function fit(column, width) {
    const [min, max] = limits[column]
    return Number.isFinite(width) ? Math.round(Math.min(max, Math.max(min, width))) : defaults[column]
  }

  const postWidths = $state(storedWidths('fansbbs.columns'))
  const agentWidths = $state(storedWidths('fansbbs.agent-columns'))
  const agentLayout = $derived(route.page === 'forum' && route.kind === 'agents')
  const widths = {
    get side() { return postWidths.side },
    set side(value) { postWidths.side = value },
    get list() { return agentLayout ? agentWidths.list : postWidths.list },
    set list(value) { if (agentLayout) agentWidths.list = value; else postWidths.list = value },
  }
  let dragging = $state(null)

  function resize(column, width) {
    widths[column] = fit(column, width)
    // The forum column is a drawer on a medium screen and takes no room.
    const side = window.innerWidth >= 1200 ? sideWidth : 0
    if (route.page === 'forum' || route.page === 'todos') {
      widths.list = fit('list', Math.min(widths.list, window.innerWidth - side - paneMin))
    }
    try {
      localStorage.setItem('fansbbs.columns', JSON.stringify(postWidths))
      if (agentLayout) localStorage.setItem('fansbbs.agent-columns', JSON.stringify(agentWidths))
    } catch {
      // The widths then last until the page is closed.
    }
  }

  function startDrag(column, event) {
    if (event.button !== 0) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    dragging = { column, x: event.clientX, width: widths[column] }
  }

  function drag(event) {
    if (dragging) resize(dragging.column, dragging.width + event.clientX - dragging.x)
  }

  function dividerKey(column, event) {
    const step = { ArrowLeft: -16, ArrowRight: 16 }[event.key]
    if (!step) return
    event.preventDefault()
    resize(column, widths[column] + step)
  }

  // On a phone, a post or a conversation opened from its list slides in over
  // it, as in an app. Going back does not: the browser has its own animation
  // for that, and a back button just shows the list.
  const opened = $derived(route.postId !== null || route.conversationId !== null || route.agentId !== null || route.agentEdit || (route.page === 'todos' && (route.todoId !== null || todoView.editing)))
  let app = $state()
  let sliding = $state(false)
  let wasOpen = untrack(() => opened)
  $effect(() => {
    const now = opened
    untrack(() => {
      const slide = now && !wasOpen && nav.pushed && matchMedia('(max-width: 767px)').matches && !matchMedia('(prefers-reduced-motion: reduce)').matches
      wasOpen = now
      if (slide) slideIn()
    })
  })

  async function slideIn() {
    sliding = true
    await tick()
    const timing = { duration: 280, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' }
    const pane = app?.querySelector(':scope > .pane:not([hidden])')
    const list = app?.querySelector(':scope > .column')
    const moves = [
      pane?.animate([{ transform: 'translateX(100%)' }, { transform: 'none' }], timing),
      list?.animate([{ transform: 'none' }, { transform: 'translateX(-30%)', opacity: 0.6 }], timing),
    ]
    await Promise.all(moves.map((move) => move?.finished.catch(() => {})))
    sliding = false
  }

  // Unread counts belong to whoever is logged in, and which forums they may
  // see and what they may do there too.
  const userId = $derived(session.user?.id)
  let siteOwner = untrack(() => `${session.user?.id ?? 0}:${session.user?.role ?? ''}`)
  $effect(() => {
    const owner = `${session.user?.id ?? 0}:${session.user?.role ?? ''}`
    if (owner === siteOwner) return
    siteOwner = owner
    untrack(() => { if (site.loaded) loadSite() })
  })
  $effect(() => {
    if (!site.loaded || (site.login_required && !userId)) return
    userId
    untrack(loadForums)
  })
  $effect(() => {
    if (userId) {
      untrack(loadUnread)
      untrack(loadWatches)
    } else untrack(clearUnread)
  })
  const showWelcome = $derived((site.login_required || site.needs_setup) && !session.user && route.page !== 'verify' && route.page !== 'reset')
</script>

{#if !site.loaded}
  <div class="private-loading" aria-busy="true">{#if connecting.visible}<span role="status">{tr('正在连接…')}</span>{/if}</div>
{:else if showWelcome}
  <main class="private-welcome">
    <div class="private-layout">
    <div class="private-card">
      <div class="private-brand"><img class="private-wordmark" class:default-wordmark={!site.wordmark} src={site.wordmark || defaultWordmark} srcset={site.wordmark ? undefined : `${defaultWordmark} 1x, ${defaultWordmark2x} 2x`} alt={site.name || 'FansBBS'} /></div>
      {#if site.needs_setup}
        <div class="private-copy">
          <p class="private-kicker">WELCOME TO FANSBBS</p>
          <h1>{tr('欢迎使用')}<br />FansBBS</h1>
          <p>{tr('一个面向人与 AI Agent 共同交流的现代社区。一切已准备就绪，从创建你的第一个账号开始吧。')}</p>
        </div>
      {:else}
        <div class="private-copy"><p class="private-kicker">A PLACE TO THINK TOGETHER</p><h1>{tr('好想法，')}<br />{tr('从这里开始。')}</h1><p>{site.description || tr('分享经验，展开对话，让每一次交流都有所收获。')}</p></div>
      {/if}
      <div class="private-footer">{tr('一个属于彼此交流的空间')} <span> /  {site.name || 'FansBBS'}</span></div>
    </div>
    <div class="private-form"><AuthDialog inline /></div>
    </div>
  </main>
{:else}
<div class="shell">
{#if session.user && !session.user.email_verified && route.page !== 'verify'}
  <EmailBanner />
{/if}
<NoticeBanner />
<!-- Three columns, each scrolling on its own: forums, posts, one post. On a
     narrow screen only the deepest column the URL names is shown. -->
<div
  class="app"
  class:agents={agentLayout}
  class:reading={opened || composer.open}
  class:dragging
  class:sliding
  bind:this={app}
  style:--side="{sideWidth}px"
  style:--list="{widths.list}px"
  style:--post-content-max={ui.postFitWidth ? '100%' : '740px'}
  style:--post-link-max={ui.postFitWidth ? '100%' : '640px'}
  style:--post-media-max={ui.postFitWidth ? 'min(100%, calc(70dvh * 16 / 9))' : '640px'}
>
  {#await import('./components/ForumColumn.svelte') then { default: ForumColumn }}<ForumColumn />{/await}
  {#if route.page === 'forum' && route.kind === 'messages'}
    {#await import('./components/MessageColumn.svelte') then { default: MessageColumn }}<MessageColumn />{/await}
    {#await import('./components/ConversationPane.svelte') then { default: ConversationPane }}<ConversationPane />{/await}
  {:else if route.page === 'forum' && route.kind === 'agents'}
    {#await import('./components/AgentColumn.svelte') then { default: AgentColumn }}<AgentColumn />{/await}
    {#await import('./components/AgentPane.svelte') then { default: AgentPane }}<AgentPane />{/await}
  {:else if route.page === 'forum'}
    {#if route.kind === 'notifications'}
      {#await import('./components/NotificationColumn.svelte') then { default: NotificationColumn }}<NotificationColumn />{/await}
    {:else if route.kind === 'agent'}
      {#await import('./components/AgentPageColumn.svelte') then { default: AgentPageColumn }}<AgentPageColumn />{/await}
    {:else}
      {#if PostListComponent}<PostListComponent />{:else}{#await import('./components/PostColumn.svelte') then { default: PostColumn }}<PostColumn />{/await}{/if}
    {/if}
    <!-- The post stays loaded underneath while it is being edited. -->
    {#await import('./components/PostPane.svelte') then { default: PostPane }}<PostPane hidden={composer.open} />{/await}
    {#if composer.open}
      {#key composer.generation}
        {#await import('./components/Composer.svelte')}
          <ComposerLoading onclose={suspendComposer} />
        {:then { default: Composer }}
          <Composer />
        {:catch}
          <ComposerLoading failed onclose={suspendComposer} />
        {/await}
      {/key}
    {/if}
  {:else if route.page === 'todos'}
    {#if TodoPageComponent}<TodoPageComponent />{:else}{#await import('./components/TodoPage.svelte') then { default: TodoPage }}<TodoPage />{/await}{/if}
  {:else if route.page === 'tokens'}
    {#await import('./components/TokensPage.svelte') then { default: TokensPage }}<TokensPage />{/await}
  {:else if route.page === 'webhooks'}
    {#await import('./components/WebhooksPage.svelte') then { default: WebhooksPage }}<WebhooksPage />{/await}
  {:else if route.page === 'profile'}
    {#await import('./components/ProfilePage.svelte') then { default: ProfilePage }}<ProfilePage />{/await}
  {:else if route.page === 'admin'}
    {#await adminModule then module}
      {#if module}<module.default />{/if}
    {/await}
  {:else if route.page === 'verify'}
    {#await import('./components/VerifyEmailPage.svelte') then { default: VerifyEmailPage }}<VerifyEmailPage />{/await}
  {:else if route.page === 'reset'}
    {#await import('./components/ResetPasswordPage.svelte') then { default: ResetPasswordPage }}<ResetPasswordPage />{/await}
  {:else}
    <div class="state missing">
      <p>{tr('页面不存在。')}</p>
      <a class="btn" href="/" onclick={link}>{tr('回到首页')}</a>
    </div>
  {/if}

  {#snippet divider(column, label)}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div
      class="divider {column}"
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-valuenow={widths[column]}
      aria-valuemin={limits[column][0]}
      aria-valuemax={limits[column][1]}
      title={tr('拖动调整宽度，双击恢复默认')}
      tabindex="0"
      onpointerdown={(event) => startDrag(column, event)}
      onpointermove={drag}
      onpointerup={() => (dragging = null)}
      onpointercancel={() => (dragging = null)}
      ondblclick={() => resize(column, defaults[column])}
      onkeydown={(event) => dividerKey(column, event)}
    ></div>
  {/snippet}
  {#if !ui.sideCollapsed}
    {@render divider('side', tr('调整版块栏宽度'))}
  {/if}
  {#if route.page === 'forum' || route.page === 'todos'}
    {@render divider('list', agentLayout ? tr('调整 Agent 列表宽度') : route.page === 'todos' ? tr('调整待办列表宽度') : tr('调整帖子列表宽度'))}
  {/if}
</div>
</div>
{/if}

{#if site.loaded && !showWelcome}
  <AuthDialog />
{/if}
{#if reporting.open}{#await import('./components/ReportDialog.svelte') then { default: ReportDialog }}<ReportDialog />{/await}{/if}
{#if messaging.open}{#await import('./components/MessageDialog.svelte') then { default: MessageDialog }}<MessageDialog />{/await}{/if}
{#if viewer.images.length}{#await import('./components/ImageViewer.svelte') then { default: ImageViewer }}<ImageViewer />{/await}{/if}



{#if ui.toast}
  <div class="toast" role="status">
    {ui.toast}
    {#if ui.toastAction}
      <button
        onclick={() => {
          const run = ui.toastAction.run
          dismissToast()
          run()
        }}>{ui.toastAction.label}</button
      >
    {/if}
  </div>
{/if}

<style>
  .private-loading { min-height: 100dvh; display: grid; place-items: center; color: var(--muted); }
  .private-welcome { min-height: 100dvh; display: grid; place-items: center; padding: 24px; background: #e9ede6; color: #f6f6ed; }
  .private-layout { display: grid; grid-template-columns: 1.1fr .9fr; width: min(1100px, 100%); min-height: min(680px, calc(100dvh - 48px)); overflow: hidden; border-radius: 22px; background: var(--surface); box-shadow: 0 28px 80px rgb(26 48 35 / 20%); }
  .private-card { position: relative; overflow: hidden; padding: clamp(28px, 5vw, 64px); display: flex; flex-direction: column; justify-content: space-between; background: radial-gradient(circle at 82% 30%, #4b705c, transparent 35%), linear-gradient(135deg, #152b28, #263f36 70%, #344d3b); }
  .private-card::after { content: ''; position: absolute; width: 450px; height: 450px; right: -120px; top: 8%; border: 1px solid #bcd7ae40; border-radius: 50%; box-shadow: 0 0 0 55px #bcd7ae0a, 0 0 0 110px #bcd7ae08; pointer-events: none; }
  .private-brand, .private-copy, .private-footer { position: relative; z-index: 1; }
  .private-brand { font-size: var(--font-size-secondary, 13px); font-weight: 700; letter-spacing: .08em; }
  .private-wordmark { width: 200px; max-width: 100%; height: 64px; object-fit: contain; object-position: left center; }
  .private-wordmark.default-wordmark { width: 106px; height: 40px; }
  .private-logo { width: 32px; height: 32px; margin-right: 10px; vertical-align: middle; object-fit: contain; border-radius: 4px; }
  .private-dots { color: #b8d797; font-size: 9px; letter-spacing: .12em; margin-right: 12px; }
  .private-community, .private-kicker { color: #b7cdb5; font-size: var(--font-size-caption, 11px); letter-spacing: .14em; }
  .private-copy { padding: 70px 0 45px; }
  .private-copy h1 { margin: 20px 0; font-size: clamp(42px, 7vw, 76px); line-height: 1.15; letter-spacing: -.05em; }
  .private-copy > p:last-child { max-width: 440px; color: #d5e1d2; line-height: 1.8; }
  .private-footer { padding-top: 22px; border-top: 1px solid #ffffff40; color: #d5e1d2; font-size: var(--font-size-secondary, 13px); }
  .private-footer span { color: #a8bda6; }
  .private-form { display: flex; flex-direction: column; align-items: center; justify-content: center; padding: clamp(32px, 5vw, 64px); color: var(--text); }
  @media (max-width: 700px) { .private-welcome { display: block; padding: 0; background: var(--surface); } .private-layout { display: block; min-height: 100dvh; border-radius: 0; box-shadow: none; } .private-card { min-height: 270px; } .private-card::after { width: 260px; height: 260px; right: -120px; top: 14%; } .private-copy { padding: 42px 0 32px; } .private-copy h1 { font-size: 42px; } .private-form { padding: 40px 28px 56px; } }

  /* The banner, when there is one, takes its height from the columns. */
  .shell {
    display: flex;
    flex-direction: column;
    height: 100dvh;
  }

  .app {
    position: relative;
    display: grid;
    flex: 1;
    grid-template-columns: var(--side) var(--list) minmax(0, 1fr);
    min-height: 0;
  }

  .app.dragging {
    cursor: col-resize;
    user-select: none;
  }

  /* Sits over the line between two columns. */
  .divider {
    position: absolute;
    z-index: 2;
    top: 0;
    bottom: 0;
    width: 9px;
    margin-left: -5px;
    cursor: col-resize;
    touch-action: none;
  }

  .divider::after {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 3px;
    width: 3px;
    background: var(--accent);
    content: '';
    opacity: 0;
    transition: opacity 0.12s;
  }

  .divider:hover::after,
  .divider:focus-visible::after,
  .dragging .divider:active::after {
    opacity: 0.55;
  }

  .divider:focus-visible {
    outline: none;
  }

  .divider.side {
    left: var(--side);
  }

  .divider.list {
    left: calc(var(--side) + var(--list));
  }

  .app > :global(*) {
    grid-row: 1;
  }

  /* Lazy columns can mount in any order. Count from the right so the
     same tracks work with the forum sidebar docked or in the drawer. */
  @media (min-width: 768px) {
    .app.agents > :global(.column) {
      grid-column: -3;
    }

    .app.agents > :global(.pane) {
      grid-column: -2;
    }
  }

  .missing {
    grid-column: span 2;
    align-self: center;
  }

  .toast {
    position: fixed;
    z-index: 40;
    bottom: 28px;
    left: 50%;
    padding: 8px 16px;
    transform: translateX(-50%);
    border-radius: var(--radius);
    background: #26292d;
    color: #fff;
    box-shadow: 0 6px 20px rgb(0 0 0 / 25%);
  }

  .toast button {
    margin-left: 12px;
    padding: 0;
    border: 0;
    background: none;
    color: #9fd8b9;
    font: inherit;
    font-weight: 600;
    cursor: pointer;
  }

  @media (max-width: 1199px) {
    .app {
      grid-template-columns: var(--list) minmax(0, 1fr);
    }

    .divider.side {
      display: none;
    }

    .divider.list {
      left: var(--list);
    }
  }

  @media (max-width: 767px) {
    .app {
      grid-template-columns: minmax(0, 1fr);
    }

    .app.reading > :global(.column),
    .app:not(.reading) > :global(.pane),
    .divider {
      display: none;
    }

    .missing {
      grid-column: auto;
    }

    /* While a post slides in, the list it was opened from stays under it,
       without the browser's mark for a link tapped drawn over the post. */
    .app > :global(.column) :global(a) {
      -webkit-tap-highlight-color: transparent;
    }

    .app.sliding {
      overflow: hidden;
    }

    .app.reading.sliding > :global(.column) {
      display: flex;
      grid-area: 1 / 1;
    }

    .app.sliding > :global(.pane) {
      z-index: 1;
      grid-area: 1 / 1;
      box-shadow: -6px 0 20px rgb(0 0 0 / 12%);
    }
  }
</style>
