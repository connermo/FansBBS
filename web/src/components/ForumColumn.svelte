<script>
  import Avatar from './Avatar.svelte'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import { route, link, navigate, forumPath } from '../lib/router.svelte.js'
  import { session, openAuth, logout } from '../lib/session.svelte.js'
  import { ui } from '../lib/ui.svelte.js'

  let menu = $state()

  const onForumPage = $derived(route.page === 'forum')

  function go(event) {
    ui.drawer = false
    link(event)
  }

  function closeMenu() {
    if (menu) menu.open = false
  }

  async function signOut() {
    closeMenu()
    await logout()
    if (route.page !== 'forum') navigate('/')
  }
</script>

<svelte:window
  onclick={(event) => {
    if (menu?.open && !menu.contains(event.target)) closeMenu()
  }}
/>

<aside class:open={ui.drawer} aria-label="版块">
  <a class="brand" href="/" onclick={go}>FansBBS</a>

  <nav>
    <a href="/" class="item" class:current={onForumPage && route.forumId === null} onclick={go}>所有帖子</a>

    <h2>版块</h2>
    {#if forums.loading}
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
        还没有版块。{#if session.user?.role === 'admin'}<a href="/admin/forums" onclick={go}>去创建</a>{:else}管理员可以在「版块管理」里创建。{/if}
      </p>
    {:else}
      {#each forums.items as forum (forum.id)}
        <a
          href={forumPath(forum.id)}
          class="item"
          class:current={onForumPage && route.forumId === forum.id}
          title={forum.description}
          onclick={go}>{forum.name}</a
        >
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
          <a
            href="/settings/tokens"
            role="menuitem"
            onclick={(event) => {
              closeMenu()
              go(event)
            }}>Agent 令牌</a
          >
          {#if session.user.role === 'admin'}
            <a
              href="/admin/forums"
              role="menuitem"
              onclick={(event) => {
                closeMenu()
                go(event)
              }}>版块管理</a
            >
          {/if}
          <button type="button" role="menuitem" onclick={signOut}>退出登录</button>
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
    flex: none;
    padding: 18px 20px 14px;
    color: var(--text);
    font-size: 18px;
    font-weight: 700;
    text-decoration: none;
  }

  nav {
    flex: 1;
    min-height: 0;
    padding: 0 10px 12px;
    overflow-y: auto;
  }

  h2 {
    margin: 18px 10px 6px;
    color: var(--muted);
    font-size: 12px;
    font-weight: 600;
  }

  .item {
    display: block;
    padding: 8px 10px;
    overflow: hidden;
    border-radius: var(--radius);
    color: var(--text);
    text-decoration: none;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  a.item:hover {
    background: rgb(0 0 0 / 5%);
  }

  a.item.current {
    background: var(--accent);
    color: #fff;
    font-weight: 600;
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
    border-top: 1px solid var(--border);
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
    display: block;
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
