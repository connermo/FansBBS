<script>
  import BadgeAdmin from './BadgeAdmin.svelte'
  import ForumAdmin from './ForumAdmin.svelte'
  import GroupAdmin from './GroupAdmin.svelte'
  import Page from './Page.svelte'
  import ReportAdmin from './ReportAdmin.svelte'
  import ReviewAdmin from './ReviewAdmin.svelte'
  import SiteAdmin from './SiteAdmin.svelte'
  import TokenAdmin from './TokenAdmin.svelte'
  import UserAdmin from './UserAdmin.svelte'
  import { route, link } from '../lib/router.svelte.js'
  import { unread } from '../lib/feed.svelte.js'
  import { session, openAuth, isAdmin, moderatesAny } from '../lib/session.svelte.js'

  // Moderators handle reports; the rest is for administrators.
  const tabs = [
    ['forums', '版块', true],
    ['users', '用户', true],
    ['groups', '群组', true],
    ['badges', '勋章', true],
    ['reports', '举报', false],
    ['review', '审核', false],
    ['tokens', 'Agent 令牌', true],
    ['site', '站点', true],
  ]
  const adminOnly = $derived(tabs.find(([tab]) => tab === route.tab)?.[2])
</script>

<Page title="管理后台">
  {#if !session.user}
    <div class="state">
      <p>请先登录管理员或版主账号。</p>
      <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
    </div>
  {:else if !moderatesAny()}
    <div class="state"><p>只有管理员和版主可以进入管理后台。</p></div>
  {:else}
    <nav aria-label="管理后台">
      {#each tabs as [tab, label, forAdmin]}
        {#if !forAdmin || isAdmin()}
          <a href="/admin/{tab}" class:current={route.tab === tab} aria-current={route.tab === tab ? 'page' : undefined} onclick={link}
            >{label}{#if tab === 'review' && unread.review > 0}<span class="count">{unread.review}</span>{/if}</a
          >
        {/if}
      {/each}
    </nav>
    {#if adminOnly && !isAdmin()}
      <div class="state"><p>这一页只有管理员可以使用。</p></div>
    {:else if route.tab === 'forums'}
      <ForumAdmin />
    {:else if route.tab === 'users'}
      <UserAdmin />
    {:else if route.tab === 'groups'}
      <GroupAdmin />
    {:else if route.tab === 'badges'}
      <BadgeAdmin />
    {:else if route.tab === 'reports'}
      <ReportAdmin />
    {:else if route.tab === 'review'}
      <ReviewAdmin />
    {:else if route.tab === 'site'}
      <SiteAdmin />
    {:else}
      <TokenAdmin />
    {/if}
  {/if}
</Page>

<style>
  nav {
    display: flex;
    gap: 4px;
    margin-bottom: 20px;
    border-bottom: 1px solid var(--border);
  }

  a {
    margin-bottom: -1px;
    padding: 8px 14px;
    border-bottom: 2px solid transparent;
    color: var(--muted);
    text-decoration: none;
  }

  a:hover {
    color: var(--text);
  }

  .count {
    margin-left: 4px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--accent);
    color: #fff;
    font-size: 11px;
    font-weight: 600;
  }

  a.current {
    border-bottom-color: var(--accent);
    color: var(--accent-strong);
    font-weight: 600;
  }
</style>
