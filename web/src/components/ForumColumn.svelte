<script>
  import Bell from '@lucide/svelte/icons/bell'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import FileText from '@lucide/svelte/icons/file-text'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import LayoutList from '@lucide/svelte/icons/layout-list'
  import LogOut from '@lucide/svelte/icons/log-out'
  import Shield from '@lucide/svelte/icons/shield'
  import Tags from '@lucide/svelte/icons/tags'
  import Users from '@lucide/svelte/icons/users'
  import User from '@lucide/svelte/icons/user'
  import Webhook from '@lucide/svelte/icons/webhook'
  import Avatar from './Avatar.svelte'
  import { forumTree, iconOf, unreadIn } from '../lib/forums.js'
  import logo from '../assets/logo.png'
  import { forums, loadForums, unread, setFilter } from '../lib/feed.svelte.js'
  import { route, link, navigate, forumPath, userPath } from '../lib/router.svelte.js'
  import { session, openAuth, logout, isAdmin, moderatesAny } from '../lib/session.svelte.js'
  import { ui } from '../lib/ui.svelte.js'

  let menu = $state()

  const listing = $derived(route.page === 'forum')
  const mine = $derived(
    listing && route.kind === 'user' && route.username.toLowerCase() === session.user?.username.toLowerCase(),
  )

  function go(event) {
    ui.drawer = false
    if (menu) menu.open = false
    link(event)
  }

  async function signOut() {
    menu.open = false
    await logout()
    if (route.page !== 'forum' || route.kind === 'bookmarks' || route.kind === 'notifications') navigate('/')
  }
</script>

<svelte:window
  onclick={(event) => {
    if (menu?.open && !menu.contains(event.target)) menu.open = false
  }}
/>

<!-- A post count opens the list it is in showing only unread posts: the
     click goes on to the link around it. -->
{#snippet count(n, unit = '篇', posts = true)}
  {#if n > 0}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <span
      class="count"
      class:posts
      aria-label="{n} {unit}未读"
      title={posts ? '只看未读' : undefined}
      onclick={posts ? () => setFilter('unread') : undefined}>{n > 99 ? '99+' : n}</span
    >
  {/if}
{/snippet}

<aside class:open={ui.drawer} aria-label="版块">
  <a class="brand" href="/" onclick={go}><img src={logo} alt="" width="30" height="30" />LinuxFans</a>

  <nav>
    <a href="/" class="item" class:current={listing && route.kind === 'all'} onclick={go}>
      <LayoutList size={16} /><span class="label">所有帖子</span>{@render count(unread.total)}
    </a>
    <a href="/tags" class="item" class:current={route.page === 'tags' || (listing && route.kind === 'tag')} onclick={go}><Tags size={16} />标签</a>
    <a href="/users" class="item" class:current={route.page === 'users'} onclick={go}><Users size={16} />用户</a>
    {#if session.user}
      <a href={userPath(session.user.username)} class="item" class:current={mine} onclick={go}><FileText size={16} />我的帖子</a>
      <a href="/bookmarks" class="item" class:current={listing && route.kind === 'bookmarks'} onclick={go}><Bookmark size={16} />我的收藏</a>
      <a href="/notifications" class="item" class:current={listing && route.kind === 'notifications'} onclick={go}>
        <Bell size={16} /><span class="label">通知</span>{@render count(unread.notifications, '条', false)}
      </a>
    {/if}

    <h2>版块</h2>
    {#if forums.loading && forums.items.length === 0}
      {#each [70, 55, 62] as width}
        <div class="item"><span class="skeleton" style:width="{width}%" style:height="14px"></span></div>
      {/each}
    {:else if forums.error}
      <div class="note">
        <p>版块加载失败</p>
        <button class="btn small" onclick={loadForums}>重试</button>
      </div>
    {:else if forums.items.length === 0}
      <p class="note">
        还没有版块。{#if isAdmin()}<a href="/admin/forums" onclick={go}>去创建</a>{:else}管理员可以在管理后台里创建。{/if}
      </p>
    {:else}
      {#each forumTree(forums.items) as { forum, depth } (forum.id)}
        {@const Icon = iconOf(forum)}
        <a
          href={forumPath(forum.id)}
          class="item"
          class:sub={depth > 0}
          class:current={listing && route.kind === 'forum' && route.forumId === forum.id}
          title={forum.description}
          onclick={go}
        >
          <span class="icon" style:color={forum.color || null}><Icon size={depth ? 14 : 16} /></span><span class="label">{forum.name}</span
          >{@render count(unreadIn(forum, forums.items, unread.forums))}
        </a>
      {/each}
    {/if}
  </nav>

  <footer>
    {#if session.user}
      <details bind:this={menu}>
        <summary>
          <Avatar user={session.user} size={30} />
          <span class="who">{session.user.display_name}</span>
        </summary>
        <div class="menu" role="menu">
          <a href="/settings/profile" role="menuitem" onclick={go}><User size={16} />个人资料</a>
          <a href="/settings/tokens" role="menuitem" onclick={go}><KeyRound size={16} />Agent 令牌</a>
          <a href="/settings/webhooks" role="menuitem" onclick={go}><Webhook size={16} />Webhook</a>
          {#if moderatesAny()}
            <a href={isAdmin() ? '/admin/forums' : '/admin/reports'} role="menuitem" onclick={go}><Shield size={16} />管理后台</a>
          {/if}
          <button type="button" role="menuitem" onclick={signOut}><LogOut size={16} />退出登录</button>
        </div>
      </details>
    {:else}
      <div class="guest">
        <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
        <button class="btn" onclick={() => openAuth('register')}>注册</button>
      </div>
    {/if}
  </footer>
</aside>

{#if ui.drawer}
  <button class="scrim" aria-label="关闭版块列表" onclick={() => (ui.drawer = false)}></button>
{/if}

<style>
  aside {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg-side);
  }

  .brand {
    display: flex;
    flex: none;
    align-items: center;
    gap: 10px;
    height: 56px;
    padding: 0 20px;
    color: var(--text);
    font-size: 22px;
    font-weight: 800;
    letter-spacing: -0.01em;
    text-decoration: none;
  }

  nav {
    flex: 1;
    min-height: 0;
    padding: 4px 10px 12px;
    overflow-y: auto;
  }

  h2 {
    margin: 22px 10px 6px;
    font-size: 15px;
    font-weight: 700;
  }

  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border-radius: var(--radius);
    color: var(--text);
    text-decoration: none;
  }

  .label {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  a.item:hover {
    background: rgb(0 0 0 / 5%);
  }

  a.item.current {
    background: var(--selected);
    font-weight: 600;
  }

  .item :global(svg) {
    color: var(--muted);
  }

  /* A forum's own colour wins over the muted grey. */
  .icon {
    display: inline-flex;
    width: 16px;
    justify-content: center;
  }

  .icon[style] :global(svg) {
    color: inherit;
  }

  .item.sub {
    padding-left: 26px;
    font-size: 13px;
  }

  .count {
    flex: none;
    min-width: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--accent);
    color: #fff;
    font-size: 12px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 20px;
    text-align: center;
  }

  .count.posts:hover {
    background: var(--accent-strong);
  }

  .skeleton {
    display: block;
  }

  .note {
    padding: 8px 10px;
    color: var(--muted);
    font-size: 13px;
  }

  .note .btn {
    margin-top: 8px;
  }

  footer {
    position: relative;
    flex: none;
    padding: 12px;
  }

  .guest {
    display: flex;
    gap: 8px;
  }

  .guest .btn {
    flex: 1;
  }

  summary {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 8px;
    border-radius: var(--radius);
    cursor: pointer;
    list-style: none;
  }

  summary::-webkit-details-marker {
    display: none;
  }

  summary:hover {
    background: rgb(0 0 0 / 5%);
  }

  .who {
    overflow: hidden;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .menu {
    position: absolute;
    right: 12px;
    bottom: calc(100% - 6px);
    left: 12px;
    padding: 6px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: 0 8px 24px rgb(0 0 0 / 12%);
  }

  .menu a,
  .menu button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    cursor: pointer;
    text-align: left;
    text-decoration: none;
  }

  .menu a:hover,
  .menu button:hover {
    background: var(--bg);
  }

  .scrim {
    display: none;
  }

  /* Below three-column width the forum list becomes a drawer. */
  @media (max-width: 1199px) {
    aside {
      position: fixed;
      z-index: 20;
      top: 0;
      bottom: 0;
      left: 0;
      width: 260px;
      transform: translateX(-100%);
      transition: transform 0.18s ease;
      visibility: hidden;
    }

    aside.open {
      transform: none;
      visibility: visible;
      box-shadow: 0 0 40px rgb(0 0 0 / 25%);
    }

    .scrim {
      position: fixed;
      z-index: 19;
      inset: 0;
      display: block;
      border: 0;
      background: rgb(0 0 0 / 35%);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    aside {
      transition: none;
    }
  }
</style>
