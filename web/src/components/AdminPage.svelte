<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Award from '@lucide/svelte/icons/award'
  import BotMessageSquare from '@lucide/svelte/icons/bot-message-square'
  import Bot from '@lucide/svelte/icons/bot'
  import ClipboardCheck from '@lucide/svelte/icons/clipboard-check'
  import Flag from '@lucide/svelte/icons/flag'
  import Gauge from '@lucide/svelte/icons/gauge'
  import History from '@lucide/svelte/icons/history'
  import LayoutList from '@lucide/svelte/icons/layout-list'
  import Mail from '@lucide/svelte/icons/mail'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import Settings from '@lucide/svelte/icons/settings'
  import ShieldAlert from '@lucide/svelte/icons/shield-alert'
  import Tags from '@lucide/svelte/icons/tags'
  import UserRound from '@lucide/svelte/icons/user-round'
  import UsersRound from '@lucide/svelte/icons/users-round'
  import ActionAdmin from './ActionAdmin.svelte'
  import AgentAdmin from './AgentAdmin.svelte'
  import BadgeAdmin from './BadgeAdmin.svelte'
  import ForumAdmin from './ForumAdmin.svelte'
  import MailAdmin from './MailAdmin.svelte'
  import LogAdmin from './LogAdmin.svelte'
  import GroupAdmin from './GroupAdmin.svelte'
  import OverviewAdmin from './OverviewAdmin.svelte'
  import Page from './Page.svelte'
  import ReportAdmin from './ReportAdmin.svelte'
  import ReviewAdmin from './ReviewAdmin.svelte'
  import SiteAdmin from './SiteAdmin.svelte'
  import TagManagement from './TagManagement.svelte'
  import TokenAdmin from './TokenAdmin.svelte'
  import UserAdmin from './UserAdmin.svelte'
  import UserDetail from './UserDetail.svelte'
  import WordAdmin from './WordAdmin.svelte'
  import { route, link } from '../lib/router.svelte.js'
  import { unread } from '../lib/feed.svelte.js'
  import { session, openAuth, isAdmin, isStaff, moderatesAny } from '../lib/session.svelte.js'

  // Moderators handle reports and review, site moderators tags too; the
  // rest is for administrators.
  const sections = $derived([
    {
      title: '',
      tabs: [{ tab: 'overview', label: tr('概览'), icon: Gauge, admin: false, staff: true }],
    },
    {
      title: tr('内容'),
      tabs: [
        { tab: 'forums', label: tr('版块'), icon: LayoutList, admin: true },
        { tab: 'tags', label: tr('标签'), icon: Tags, admin: false, staff: true },
        { tab: 'reports', label: tr('举报|admin'), icon: Flag, admin: false },
        { tab: 'review', label: tr('审核|admin'), icon: ClipboardCheck, admin: false, count: () => unread.review },
        { tab: 'words', label: tr('敏感词'), icon: ShieldAlert, admin: true },
      ],
    },
    {
      title: tr('成员'),
      tabs: [
        { tab: 'users', label: tr('用户'), icon: UserRound, admin: true },
        { tab: 'groups', label: tr('群组'), icon: UsersRound, admin: true },
        { tab: 'badges', label: tr('勋章'), icon: Award, admin: true },
      ],
    },
    {
      title: tr('系统'),
      tabs: [
        { tab: 'agents', label: tr('托管 Agent'), icon: BotMessageSquare, admin: true },
        { tab: 'tokens', label: tr('Agent 令牌'), icon: Bot, admin: true },
        { tab: 'site', label: tr('站点'), icon: Settings, admin: true },
        { tab: 'mail', label: tr('邮件'), icon: Mail, admin: true },
        { tab: 'actions', label: tr('操作日志'), icon: History, admin: true },
        { tab: 'logs', label: tr('日志'), icon: ScrollText, admin: true },
      ],
    },
  ])
  const current = $derived(sections.flatMap((s) => s.tabs).find((t) => t.tab === route.tab))
  const may = (t) => (t.admin ? isAdmin() : t.staff ? isStaff() : true)

  const minNav = 150, maxNav = 320, defaultNav = 184
  function savedNavWidth() {
    try {
      const value = Number(localStorage.getItem('fansbbs.adminNavWidth'))
      return value >= minNav && value <= maxNav ? value : defaultNav
    } catch { return defaultNav }
  }
  let navWidth = $state(savedNavWidth())
  let dragStart = null
  function setNavWidth(value) {
    navWidth = Math.round(Math.max(minNav, Math.min(maxNav, value)))
    try { localStorage.setItem('fansbbs.adminNavWidth', String(navWidth)) } catch { /* Keep it for this visit. */ }
  }
  function startResize(event) {
    if (event.button !== 0) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    dragStart = { x: event.clientX, width: navWidth }
  }
  function resize(event) {
    if (dragStart) setNavWidth(dragStart.width + event.clientX - dragStart.x)
  }
  function resizeKey(event) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    setNavWidth(navWidth + (event.key === 'ArrowLeft' ? -16 : 16))
  }
</script>

<Page title={tr('管理后台')} wide>
  {#if !session.user}
    <div class="state">
      <p>{tr('请先登录管理员或版主账号。')}</p>
      <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
    </div>
  {:else if !moderatesAny()}
    <div class="state"><p>{tr('只有管理员和版主可以进入管理后台。')}</p></div>
  {:else}
    <div class="console" style:--admin-nav-width="{navWidth}px">
      <nav aria-label={tr('管理后台')}>
        {#each sections as section (section.title)}
          {#if section.tabs.some(may)}
            {#if section.title}<h2>{section.title}</h2>{/if}
            {#each section.tabs as t (t.tab)}
              {#if may(t)}
                {@const Icon = t.icon}
                <a href="/admin/{t.tab}" class:current={route.tab === t.tab} aria-current={route.tab === t.tab ? 'page' : undefined} onclick={link}>
                  <Icon size={16} /><span class="label">{t.label}</span>
                  {#if t.count?.() > 0}<span class="count">{t.count()}</span>{/if}
                </a>
              {/if}
            {/each}
          {/if}
        {/each}
      </nav>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class="nav-divider" role="separator" aria-label={tr('调整管理菜单宽度')} aria-orientation="vertical" aria-valuenow={navWidth} aria-valuemin={minNav} aria-valuemax={maxNav} tabindex="0" title={tr('拖动调整宽度，双击恢复默认')} onpointerdown={startResize} onpointermove={resize} onpointerup={() => dragStart = null} onpointercancel={() => dragStart = null} ondblclick={() => setNavWidth(defaultNav)} onkeydown={resizeKey}></div>
      <div class="content">
        {#if current?.admin && !isAdmin()}
          <div class="state"><p>{tr('这一页只有管理员可以使用。')}</p></div>
        {:else if current && !may(current)}
          <div class="state"><p>{tr('这一页只有管理员和全站版主可以使用。')}</p></div>
        {:else if route.tab === 'overview'}
          <OverviewAdmin />
        {:else if route.tab === 'forums'}
          <ForumAdmin />
        {:else if route.tab === 'users' && route.username}
          <UserDetail />
        {:else if route.tab === 'users'}
          <UserAdmin />
        {:else if route.tab === 'groups'}
          <GroupAdmin />
        {:else if route.tab === 'badges'}
          <BadgeAdmin />
        {:else if route.tab === 'tags'}
          <TagManagement />
        {:else if route.tab === 'reports'}
          <ReportAdmin />
        {:else if route.tab === 'review'}
          <ReviewAdmin />
        {:else if route.tab === 'words'}
          <WordAdmin />
        {:else if route.tab === 'site'}
          <SiteAdmin />
        {:else if route.tab === 'agents'}
          <AgentAdmin />
        {:else if route.tab === 'mail'}
          <MailAdmin />
        {:else if route.tab === 'actions'}
          <ActionAdmin />
        {:else if route.tab === 'logs'}
          <LogAdmin />
        {:else}
          <TokenAdmin />
        {/if}
      </div>
    </div>
  {/if}
</Page>

<style>
  .console {
    display: flex;
    height: 100%;
    min-height: 0;
  }

  nav {
    flex: none;
    width: var(--admin-nav-width);
    overflow-y: auto;
    padding: 16px 10px;
    border-right: 1px solid var(--border);
    background: var(--bg);
  }

  .nav-divider {
    flex: none;
    width: 8px;
    margin-left: -4px;
    margin-right: -4px;
    position: relative;
    z-index: 1;
    cursor: col-resize;
    touch-action: none;
  }
  .nav-divider::after { content: ''; position: absolute; top: 0; bottom: 0; left: 3px; width: 2px; background: transparent; }
  .nav-divider:hover::after, .nav-divider:focus-visible::after { background: var(--accent); opacity: .6; }

  nav h2 {
    margin: 14px 10px 6px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  nav h2:first-child {
    margin-top: 0;
  }

  nav a {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 10px;
    border-radius: var(--radius);
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    text-decoration: none;
  }

  nav a :global(svg) {
    color: var(--muted);
  }

  nav a:hover {
    background: var(--tint);
  }

  nav a.current {
    background: var(--selected);
    font-weight: 600;
  }

  .label {
    flex: 1;
  }

  .count {
    min-width: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--accent-fill);
    color: #fff;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 18px;
    text-align: center;
  }

  /* No wider than reads well, in the middle of what is left of the page. */
  .content {
    flex: 1;
    min-width: 0;
    min-height: 0;
    max-width: 1024px;
    margin: 0 auto;
    padding: 24px 32px 48px;
    overflow-y: auto;
  }

  @media (max-width: 767px) {
    .nav-divider { display: none; }
    .console {
      flex-direction: column;
    }

    nav {
      display: flex;
      width: auto;
      gap: 4px;
      padding: 8px;
      overflow-x: auto;
      overflow-y: hidden;
      border-right: 0;
      border-bottom: 1px solid var(--border);
    }

    nav h2 {
      display: none;
    }

    nav a {
      flex: none;
    }

    .content {
      width: 100%;
      padding: 16px;
    }
  }
</style>
