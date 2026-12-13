<script>
  import LanguageSelect from './LanguageSelect.svelte'
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import ClipboardList from '@lucide/svelte/icons/clipboard-list'
  import { todoInbox, startTodoInbox } from '../lib/todos.svelte.js'
  import Bell from '@lucide/svelte/icons/bell'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import FileText from '@lucide/svelte/icons/file-text'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import House from '@lucide/svelte/icons/house'
  import Lock from '@lucide/svelte/icons/lock'
  import LogIn from '@lucide/svelte/icons/log-in'
  import Mail from '@lucide/svelte/icons/mail'
  import Palette from '@lucide/svelte/icons/palette'
  import Monitor from '@lucide/svelte/icons/monitor'
  import Moon from '@lucide/svelte/icons/moon'
  import Sun from '@lucide/svelte/icons/sun'
  import Bot from '@lucide/svelte/icons/bot'
  import LogOut from '@lucide/svelte/icons/log-out'
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close'
  import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open'
  import Shield from '@lucide/svelte/icons/shield'
  import Tag from '@lucide/svelte/icons/tag'
  import Users from '@lucide/svelte/icons/users'
  import User from '@lucide/svelte/icons/user'
  import Webhook from '@lucide/svelte/icons/webhook'
  import Avatar from './Avatar.svelte'
  import ForumIcon from './ForumIcon.svelte'
  import Select from './Select.svelte'
  import { forumSections, unreadIn } from '../lib/forums.js'
  // logo-source.png is the penguin these are made from, for when another
  // size is needed, and logo-wordmark.png the logo with the name, which
  // wordmark.png is made from; neither is part of the page.
  import logo from '../assets/logo.png'
  import logo2x from '../assets/logo@2x.png'
  import defaultWordmark from '../assets/wordmark.png'
  import defaultWordmark2x from '../assets/wordmark@2x.png'
  import { site } from '../lib/site.svelte.js'
  import { forums, loadForums, unread } from '../lib/feed.svelte.js'
  import { route, link, navigate, forumPath, userPath } from '../lib/router.svelte.js'
  import { session, openAuth, logout, isAdmin, isStaff, moderatesAny } from '../lib/session.svelte.js'
  import { tags, loadTags, tagPath } from '../lib/tags.svelte.js'
  import { ui, toggleSide } from '../lib/ui.svelte.js'
  import { theme, setTheme, palettes, setPalette } from '../lib/theme.svelte.js'

  $effect(() => startTodoInbox(session.user?.id))

  const themeNames = $derived({ system: tr('跟随系统'), dark: tr('暗色'), light: tr('浅色') })
  const themeOptions = $derived(['system', 'light', 'dark'].map((value) => ({ value, label: themeNames[value] })))
  const themeIcon = $derived({ system: Monitor, light: Sun, dark: Moon }[theme.preference])

  let menu = $state()
  // Shrunk to icons, names show as tooltips. The drawer of a narrower
  // screen is always full width, whatever was chosen.
  const tip = (name) => (ui.sideCollapsed ? name : undefined)

  const listing = $derived(route.page === 'forum')
  const sections = $derived(forumSections(forums.items, forums.groups))
  const mine = $derived(
    listing && route.kind === 'user' && route.username.toLowerCase() === session.user?.username.toLowerCase(),
  )

  // Tags in use, most used first; the first few show until asked for all.
  loadTags()
  const shownTags = 8
  let allTags = $state(false)
  const usedTags = $derived(tags.items.filter((t) => t.post_count > 0).toSorted((a, b) => b.post_count - a.post_count || a.name.localeCompare(b.name)))
  const currentTag = (t) => listing && route.kind === 'tag' && route.tag.toLowerCase() === t.name.toLowerCase()

  function go(event) {
    ui.drawer = false
    if (menu) menu.open = false
    link(event, { refresh: true })
  }

  async function signOut() {
    menu.open = false
    await logout()
    if (route.page !== 'forum' || ['bookmarks', 'notifications', 'messages', 'agents'].includes(route.kind)) navigate('/')
  }
  const loadingIndicator = delayedLoading(() => forums.loading && forums.items.length === 0, () => session.user?.id)
</script>

<svelte:window
  onclick={(event) => {
    if (menu?.open && !menu.contains(event.target)) menu.open = false
  }}
/>

{#snippet count(n, kind = 'posts')}
  {#if n > 0}
    <span class="count" aria-label="{kind === 'tasks' ? tr('{0} 项未读', n)
      : kind === 'notifications' ? tr('{0} 条未读', n)
      : kind === 'messages' ? tr('{0} 个对话未读', n)
      : tr('{0} 篇未读', n)}">{n > 99 ? '99+' : n}</span>
  {/if}
{/snippet}

<aside class:open={ui.drawer} class:collapsed={ui.sideCollapsed} aria-label={tr('版块')}>
  <div class="brand-row">
    <a class="brand" href="/" title={tip(site.name || 'FansBBS')} onclick={go}><img class="brand-logo" class:has-wordmark={true} src={site.logo || logo} srcset={site.logo ? undefined : `${logo} 1x, ${logo2x} 2x`} alt="" width="30" height="30" /><img class="brand-wordmark" class:default-wordmark={!site.wordmark} src={site.wordmark || defaultWordmark} srcset={site.wordmark ? undefined : `${defaultWordmark} 1x, ${defaultWordmark2x} 2x`} alt={site.name || 'FansBBS'} /></a>
    <div class="appearance">
      <LanguageSelect />
      <Select
        value={theme.palette}
        options={palettes}
        label="{tr('配色模板：')}{palettes.find((p) => p.value === theme.palette).label}"
        icon={Palette}
        align="end"
        onchange={setPalette}
      >
        {#snippet optionAvatar(option)}
          <span class="swatch" data-palette={option.value} aria-hidden="true"></span>
        {/snippet}
      </Select>
      <Select
        value={theme.preference}
        options={themeOptions}
        label="{tr('外观：')}{themeNames[theme.preference]}"
        icon={themeIcon}
        align="end"
        onchange={setTheme}
      />
    </div>
  </div>

  <nav>
    <a href="/" class="item" class:current={listing && route.kind === 'all'} title={tip(tr('首页'))} onclick={go}>
      <House size={16} /><span class="label">{tr('首页')}</span>{@render count(unread.total)}
    </a>
    {#if session.user}
      <a href="/agents" class="item" class:current={listing && route.kind === 'agents'} title={tip('Agent')} onclick={go}
        ><Bot size={16} /><span class="label">Agent</span>{#if unread.agents > 0}<span class="count agent-pending" aria-label="{tr('{0} 个对话等你确认', unread.agents)}" title={tr('有操作等你确认')}>{unread.agents > 99 ? '99+' : unread.agents}</span>{/if}</a
      >
      <a href="/following" class="item" class:current={listing && route.kind === 'following'} title={tip(tr('关注的人'))} onclick={go}
        ><Users size={16} /><span class="label">{tr('关注的人')}</span></a
      >
      <a href={userPath(session.user.username)} class="item" class:current={mine} title={tip(tr('我的帖子'))} onclick={go}
        ><FileText size={16} /><span class="label">{tr('我的帖子')}</span></a
      >
      <a href="/bookmarks" class="item" class:current={listing && route.kind === 'bookmarks'} title={tip(tr('我的收藏'))} onclick={go}
        ><Bookmark size={16} /><span class="label">{tr('我的收藏')}</span></a
      >
      <a href="/todos" class="item" class:current={route.page === 'todos' && !route.forumId} title={tip(tr('我的待办'))} onclick={go}>
        <ClipboardList size={16} /><span class="label">{tr('我的待办')}</span>{@render count(todoInbox.pending, 'tasks')}
      </a>
      <a href="/notifications" class="item" class:current={listing && route.kind === 'notifications'} title={tip(tr('通知'))} onclick={go}>
        <Bell size={16} /><span class="label">{tr('通知')}</span>{@render count(unread.notifications + todoInbox.items.filter((n) => !n.read).length, 'notifications')}
      </a>
      <a href="/messages" class="item" class:current={listing && route.kind === 'messages'} title={tip(tr('私信'))} onclick={go}>
        <Mail size={16} /><span class="label">{tr('私信')}</span>{@render count(unread.messages, 'messages')}
      </a>
    {/if}

    <!-- Forums in a group go under its name; those in none, under 版块. -->
    {#if !sections[0]?.group}<h2><span class="label">{tr('版块')}</span></h2>{/if}
    {#if forums.loading && forums.items.length === 0}
      {#if loadingIndicator.visible}
      {#each [70, 55, 62] as width}
        <div class="item"><span class="skeleton" style:width="{width}%" style:height="14px"></span></div>
      {/each}
      {/if}
    {:else if forums.error}
      <div class="note">
        <p>{tr('版块加载失败')}</p>
        <button class="btn small" onclick={loadForums}>{tr('重试')}</button>
      </div>
    {:else if forums.items.length === 0}
      <p class="note">
        {tr('还没有版块。')}{#if isAdmin()}<a href="/admin/forums" onclick={go}>{tr('去创建')}</a>{:else}{tr('管理员可以在管理后台里创建。')}{/if}
      </p>
    {:else}
      {#each sections as section (section.group?.id ?? 0)}
        {#if section.group}<h2><span class="label">{section.group.name}</span></h2>{/if}
        {#each section.entries as { forum, depth } (forum.id)}
          <a
            href={forumPath(forum.id)}
            class="item"
            class:sub={depth > 0}
            class:current={((listing && route.kind === 'forum') || route.page === 'todos') && route.forumId === forum.id}
            title={ui.sideCollapsed ? [forum.name, forum.description].filter(Boolean).join('：') : forum.description}
            onclick={go}
          >
            <!-- Shrunk to icons, a forum without one of its own shows its first character. -->
            {#if ui.sideCollapsed && !forum.icon}
              <span class="initial" class:sub={depth > 0} style:--forum-color={forum.color || null} aria-hidden="true">{[...forum.name][0]}</span>
            {:else}
              <span class="icon" style:color={forum.color || null}><ForumIcon name={forum.icon} size={depth ? 14 : 16} /></span>
            {/if}<span class="label">{forum.name}</span
            >{#if !forum.permissions.view.includes('everyone')}<span class="private" title={tr('不公开的版块')}><Lock size={12} /></span>{/if}{@render count(
              unreadIn(forum, forums.items, unread.forums),
            )}
          </a>
        {/each}
      {/each}
    {/if}

    <!-- Shrunk to icons, a column of the same # would tell tags apart by
         nothing; they are left to the full column. -->
    {#if usedTags.length > 0 || isStaff()}
      <div class="tags">
        <h2><span class="label">{tr('标签')}</span>{#if isStaff()}<a class="manage" href="/admin/tags" onclick={go}>{tr('管理')}</a>{/if}</h2>
        {#each allTags ? usedTags : usedTags.slice(0, shownTags) as t (t.id)}
          <a href={tagPath(t.name)} class="item" class:current={currentTag(t)} title={t.description || undefined} onclick={go}
            ><span class="icon"><Tag size={14} /></span><span class="label">{t.name}</span>{@render count(unread.tags[t.id] ?? 0)}</a
          >
        {:else}
          <p class="note">{tr('还没有帖子用上标签。')}</p>
        {/each}
        {#if usedTags.length > shownTags}
          <button class="item more" onclick={() => (allTags = !allTags)}>{allTags ? tr('收起') : tr('全部 {0} 个标签', usedTags.length)}</button>
        {/if}
      </div>
    {/if}
  </nav>

  <footer>
    {#if session.user}
      <details bind:this={menu}>
        <summary title={tip(session.user.display_name)}>
          <Avatar user={session.user} size={30} />
          <span class="who label">{session.user.display_name}</span>
        </summary>
        <div class="menu" role="menu">
          <a href="/settings/profile" role="menuitem" onclick={go}><User size={16} />{tr('个人资料')}</a>
          <a href="/settings/tokens" role="menuitem" onclick={go}><KeyRound size={16} />{tr('Agent 令牌')}</a>
          <a href="/settings/webhooks" role="menuitem" onclick={go}><Webhook size={16} />Webhook</a>
          {#if moderatesAny()}
            <a href={isStaff() ? '/admin/overview' : '/admin/reports'} role="menuitem" onclick={go}><Shield size={16} />{tr('管理后台')}</a>
          {/if}
          <button type="button" role="menuitem" onclick={signOut}><LogOut size={16} />{tr('退出登录')}</button>
        </div>
      </details>
    {:else}
      <div class="guest">
        <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
        <button class="btn" onclick={() => openAuth('register')}>{tr('注册')}</button>
      </div>
      <button class="icon-btn guest-icon" aria-label={tr('登录')} title={tr('登录或注册')} onclick={() => openAuth('login')}><LogIn size={18} /></button>
    {/if}
    <button
      class="icon-btn toggle"
      aria-label={ui.sideCollapsed ? tr('展开侧栏') : tr('折叠侧栏')}
      title={ui.sideCollapsed ? tr('展开侧栏') : tr('折叠为图标')}
      aria-pressed={ui.sideCollapsed}
      onclick={toggleSide}
    >
      {#if ui.sideCollapsed}<PanelLeftOpen size={18} />{:else}<PanelLeftClose size={18} />{/if}
    </button>
  </footer>
</aside>

{#if ui.drawer}
  <button class="scrim" aria-label={tr('关闭版块列表')} onclick={() => (ui.drawer = false)}></button>
{/if}

<style>
  aside {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg-side);
  }

  .brand-row {
    display: flex;
    flex: none;
    align-items: center;
    gap: 4px;
    height: 56px;
    padding: 0 12px 0 20px;
  }

  .brand {
    display: flex;
    flex: 1;
    align-items: center;
    align-self: stretch;
    min-width: 0;
  }

  .brand-wordmark { width: 100%; max-width: 150px; max-height: 40px; object-fit: contain; object-position: left center; }
  .brand-wordmark.default-wordmark { width: 106px; height: 40px; }
  .brand-logo.has-wordmark { display: none; }
  .brand-logo { flex: none; object-fit: contain; border-radius: 4px; }

  nav {
    flex: 1;
    min-height: 0;
    padding: 4px 10px 12px;
    overflow-y: auto;
  }

  h2 {
    margin: 18px 10px 4px;
    font-size: var(--font-size-body, 14px);
    font-weight: 700;
  }

  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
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
    background: var(--tint);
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

  .initial {
    display: inline-flex;
    width: 22px;
    height: 22px;
    align-items: center;
    justify-content: center;
    border-radius: 6px;
    background: var(--tint);
    color: var(--forum-color, var(--muted));
    font-size: var(--font-size-secondary, 12px);
    font-weight: 600;
  }

  .initial.sub {
    width: 18px;
    height: 18px;
    font-size: var(--font-size-secondary, 11px);
  }

  :global(:root[data-theme='dark']) .initial {
    color: color-mix(in srgb, var(--forum-color, var(--muted)) 55%, white);
    color: oklch(from var(--forum-color, var(--muted)) max(l, 0.72) c h);
  }

  .item.sub {
    padding-left: 26px;
    font-size: var(--font-size-secondary, 12px);
  }

  .private {
    display: inline-flex;
    flex: none;
  }

  .count {
    flex: none;
    min-width: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--badge-fill, var(--accent-fill));
    color: #fff;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 20px;
    text-align: center;
  }

  .agent-pending {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .skeleton {
    display: block;
  }

  .tags h2 {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }

  .manage {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    font-weight: 400;
    text-decoration: none;
  }

  .manage:hover {
    color: var(--text);
  }

  button.item {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .more {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  button.item:hover {
    background: var(--tint);
  }

  .note {
    padding: 8px 10px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .note .btn {
    margin-top: 8px;
  }

  footer {
    position: relative;
    display: flex;
    flex: none;
    align-items: center;
    gap: 6px;
    padding: 12px;
  }

  .swatch {
    width: 24px;
    height: 14px;
    border-radius: 4px;
    background: linear-gradient(110deg, var(--ink) 40%, var(--pastel) 40% 72%, var(--paper) 72%);
    box-shadow: inset 0 0 0 1px var(--row-border);
  }

  .swatch[data-palette^='adobe-'] {
    width: 40px;
    background: linear-gradient(105deg, var(--navy) 20%, var(--ink) 20% 40%, var(--pastel) 40% 60%, var(--paper) 60% 80%, var(--signal) 80%);
  }

  .appearance {
    display: flex;
    flex: none;
    align-items: center;
  }

  .appearance :global(.icon-btn) {
    width: 34px;
    height: 34px;
  }

  footer details,
  .guest {
    flex: 1;
    min-width: 0;
  }

  /* Signing in and up, one above the other, large enough to hit. */
  .guest {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-bottom: 4px;
  }

  .guest-icon {
    display: none;
  }

  .toggle {
    flex: none;
    color: var(--muted);
  }

  /* Beside the lower of the two buttons, not between them. */
  footer:has(.guest) .toggle {
    align-self: flex-end;
    margin-bottom: 6px;
  }

  .guest .btn {
    height: 38px;
    font-size: var(--font-size-body, 15px);
    font-weight: 600;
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
    background: var(--tint);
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

  /* Shrunk to icons: names are kept for screen readers and shown as
     tooltips, unread counts become badges on the icons. */
  @media (min-width: 1200px) {
    .collapsed .label {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }

    .collapsed .brand-row {
      padding: 0;
    }

    .collapsed .brand {
      justify-content: center;
    }

    .collapsed .brand .brand-logo { display: block; }
    .collapsed .brand .brand-wordmark {
      display: none;
    }

    .collapsed nav {
      padding: 4px 8px 12px;
    }

    .collapsed .appearance {
      display: none;
    }

    .collapsed .item,
    .collapsed .item.sub {
      position: relative;
      justify-content: center;
      padding: 7px 0;
    }

    .collapsed .tags {
      display: none;
    }

    .collapsed h2 {
      height: 1px;
      margin: 12px 6px;
      background: var(--border);
    }

    .collapsed .count {
      position: absolute;
      top: 1px;
      left: calc(50% + 4px);
      min-width: 16px;
      padding: 0 4px;
      font-size: 10px;
      line-height: 16px;
    }

    .collapsed .note,
    .collapsed .private,
    .collapsed .guest {
      display: none;
    }

    .collapsed .guest-icon {
      display: inline-flex;
    }

    .collapsed footer {
      flex-direction: column;
      padding: 10px 0;
    }

    .collapsed footer .toggle {
      align-self: auto;
      margin-bottom: 0;
    }

    .collapsed footer details {
      flex: none;
    }

    .collapsed summary {
      padding: 4px;
    }

    .collapsed .menu {
      right: auto;
      bottom: 6px;
      left: calc(100% + 4px);
      width: 180px;
      z-index: 30;
    }
  }

  /* The drawer of a narrower screen has no use for the switch. */
  @media (max-width: 1199px) {
    .toggle {
      display: none;
    }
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

  /* A size up on a phone, to be read and tapped held in the hand. */
  @media (max-width: 767px) {
    aside {
      width: 280px;
      font-size: var(--font-size-body, 16px);
    }

    .appearance :global(.icon-btn) {
      width: 44px;
      height: 44px;
    }

    .appearance :global(.menu button) {
      min-height: 44px;
      font-size: var(--font-size-body, 15px);
    }

    h2 {
      margin: 20px 12px 6px;
      font-size: var(--font-size-body, 15px);
    }

    .item {
      gap: 10px;
      padding: 9px 12px;
    }

    .item > :global(svg) {
      width: 18px;
      height: 18px;
    }

    .icon {
      zoom: 1.125;
    }

    .initial {
      width: 26px;
      height: 26px;
      font-size: var(--font-size-body, 14px);
    }

    .initial.sub {
      width: 22px;
      height: 22px;
      font-size: var(--font-size-secondary, 13px);
    }

    .item.sub {
      padding-left: 30px;
      font-size: var(--font-size-body, 15px);
    }

    .count {
      min-width: 22px;
      font-size: var(--font-size-label, 12px);
      line-height: 22px;
    }

    .manage,
    .more,
    .note {
      font-size: var(--font-size-secondary, 14px);
    }

    .menu a,
    .menu button {
      padding: 10px 12px;
      font-size: var(--font-size-body, 16px);
    }

    /* Taller under a finger. */
    .guest {
      gap: 10px;
    }

    .guest .btn {
      height: 46px;
      font-size: var(--font-size-body, 16px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    aside {
      transition: none;
    }
  }
</style>
