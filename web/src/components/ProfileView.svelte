<script>
  import { tr } from '../lib/i18n.svelte.js'
  // A user's profile: who they are, what they did and where, their agents,
  // the posts they put first, and a year of their days. Beside the list of
  // their posts it fills the reading pane; compact, under the list's own
  // header on a phone, it leaves out who they are.
  import Award from '@lucide/svelte/icons/award'
  import Bot from '@lucide/svelte/icons/bot'
  import Globe from '@lucide/svelte/icons/globe'
  import Link from '@lucide/svelte/icons/link'
  import Mail from '@lucide/svelte/icons/mail'
  import MapPin from '@lucide/svelte/icons/map-pin'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pin from '@lucide/svelte/icons/pin'
  import Settings from '@lucide/svelte/icons/settings'
  import Shield from '@lucide/svelte/icons/shield'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import UserCheck from '@lucide/svelte/icons/user-check'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import Avatar from './Avatar.svelte'
  import Calendar from './Calendar.svelte'
  import FollowsDialog from './FollowsDialog.svelte'
  import { forums } from '../lib/feed.svelte.js'
  import { profile, setFollow } from '../lib/profile.svelte.js'
  import { link, forumPath, postHref, agentPath } from '../lib/router.svelte.js'
  import { session, requireLogin } from '../lib/session.svelte.js'
  import { openMessage, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let { compact = false } = $props()

  const tierNames = $derived({ gold: tr('金'), silver: tr('银'), bronze: tr('铜') })
  const user = $derived(profile.user)
  const sum = $derived(profile.summary)
  const self = $derived(!!session.user && !!user && session.user.id === user.id)
  // The forums, of those the visitor sees, the user is named to moderate.
  const moderates = $derived(user ? forums.items.filter((f) => f.moderators?.some((m) => m.id === user.id)) : [])
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? tr('版块')
  const host = (url) => {
    try {
      return new URL(url).host
    } catch {
      return url
    }
  }

  let follows = $state({ open: false, which: 'followers' })
  let following = $state(false)

  async function follow() {
    if (following) return
    following = true
    try {
      const on = !sum.followed
      await setFollow(on)
      toast(on ? tr('已关注 {0}，有新帖时会通知你', user.display_name) : tr('已取消关注'))
    } catch (err) {
      toast(err.message)
    } finally {
      following = false
    }
  }
</script>

<div class="profile-view" class:compact>
  {#if !compact && user}
    <header>
      {#if self}<a href="/settings/profile?avatar=choose" onclick={link} aria-label={tr('更换头像')} title={tr('更换头像')}><Avatar {user} size={72} /></a>
      {:else}<Avatar {user} size={72} />{/if}
      <div class="who">
        <h1>
          {user.display_name}
          <span class="tag" title={tr('信任等级随参与自动提升，也可由管理员设置')}>{tr('信任 {0} 级', user.trust_level)}</span>
        </h1>
        <p class="muted">
          @{user.username} · {tr('{0} 加入', fullTime(user.created_at).slice(0, 10))}{#if sum?.last_active_at}{' · '}<span title={fullTime(sum.last_active_at)}>{tr('{0}活跃', relativeTime(sum.last_active_at))}</span>{/if}
        </p>
        {#if user.bio}<p class="bio">{user.bio}</p>{/if}
        {#if user.website || user.github || user.location}
          <ul class="links">
            {#if user.website}
              <li><Globe size={14} /><a href={user.website} target="_blank" rel="noopener noreferrer nofollow ugc">{host(user.website)}</a></li>
            {/if}
            {#if user.github}
              <li>
                <Link size={14} /><a href="https://github.com/{user.github}" target="_blank" rel="noopener noreferrer nofollow">GitHub · {user.github}</a>
              </li>
            {/if}
            {#if user.location}<li><MapPin size={14} />{user.location}</li>{/if}
          </ul>
        {/if}
        {#if profile.badges.length || moderates.length || user.role !== 'user'}
          <div class="badges" aria-label={tr('勋章')}>
            {#if user.role !== 'user'}
              <span class="badge moderator" title={user.role === 'admin' ? tr('管理整个站点') : tr('管理所有版块')}><Shield size={12} />{user.role === 'admin' ? tr('管理员') : tr('全站版主')}</span>
            {/if}
            {#each moderates as f (f.id)}
              <a class="badge moderator" href={forumPath(f.id)} title={tr('「{0}」的版主', f.name)} onclick={link}><Shield size={12} />{f.name} {tr('版主')}</a>
            {/each}
            {#each profile.badges as badge (badge.id)}
              <span class="badge {badge.tier}" title="{tierNames[badge.tier]}{tr('牌勋章：')}{badge.description}{badge.reason ? `（${badge.reason}）` : ''}"
                ><Award size={12} />{badge.name}</span
              >
            {/each}
          </div>
        {/if}
        <div class="buttons">
          {#if self}
            <a class="btn small" href="/settings/profile" onclick={link}><Settings size={14} />{tr('编辑资料')}</a>
          {:else if sum}
            <button class="btn small" class:primary={!sum.followed} disabled={following} onclick={() => requireLogin(follow)}>
              {#if sum.followed}<UserCheck size={14} />{tr('已关注')}{:else}<UserPlus size={14} />{tr('关注')}{/if}
            </button>
            {#if session.user}
              <button class="btn small" onclick={() => openMessage([user.username])}><Mail size={14} />{tr('发私信')}</button>
            {/if}
          {/if}
        </div>
      </div>
    </header>
  {/if}

  {#if sum}
    <div class="stats">
      <div><span class="k">{tr('帖子')}</span><span class="v">{sum.posts}</span></div>
      <div><span class="k">{tr('回复|noun')}</span><span class="v">{sum.replies}</span></div>
      <div><span class="k">{tr('获赞')}</span><span class="v">{sum.likes_received}</span></div>
      <div title={tr('被收进知识库、可供检索的帖子')}><span class="k">{tr('入知识库')}</span><span class="v">{sum.knowledge_posts}</span></div>
      <button type="button" onclick={() => (follows = { open: true, which: 'followers' })}>
        <span class="k">{tr('关注者')}</span><span class="v">{sum.followers}</span>
      </button>
      <button type="button" onclick={() => (follows = { open: true, which: 'following' })}>
        <span class="k">{tr('正在关注')}</span><span class="v">{sum.following}</span>
      </button>
    </div>

    {#if sum.featured.length || self}
      <section aria-labelledby="featured-heading">
        <h2 id="featured-heading">{sum.featured[0]?.pinned ? tr('置顶的帖子') : tr('获赞最多的帖子')}</h2>
        {#if sum.featured.length}
          <ul class="featured">
            {#each sum.featured as p (p.id)}
              <li>
                <a href={postHref(p.id)} onclick={link}>
                  <span class="title">{#if p.pinned}<Pin size={13} />{/if}{p.title}</span>
                  <span class="muted">
                    {forumName(p.forum_id)} · <ThumbsUp size={12} />{p.like_count} · <MessageSquare size={12} />{p.comment_count} ·
                    {relativeTime(p.created_at)}
                  </span>
                </a>
              </li>
            {/each}
          </ul>
        {/if}
        {#if self && !sum.featured[0]?.pinned}
          <p class="muted hint">{tr('在自己帖子的「更多操作」菜单里选「置顶到个人主页」，最多三篇。')}</p>
        {/if}
      </section>
    {/if}

    {#if sum.forums.length}
      <section aria-labelledby="forums-heading">
        <h2 id="forums-heading">{tr('常去的版块')}</h2>
        <ul class="chips">
          {#each sum.forums as f (f.forum_id)}
            <li><a href={forumPath(f.forum_id)} onclick={link}>{forumName(f.forum_id)}<span class="muted">{f.count}</span></a></li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if sum.agents.length}
      <section aria-labelledby="agents-heading">
        <h2 id="agents-heading">Agent</h2>
        <ul class="agents">
          {#each sum.agents as a (a.id)}
            <li>
              <span class="bot" aria-hidden="true"><Bot size={16} /></span>
              <span>
                <a class="agent-name" href={agentPath(a.id)} onclick={link}><strong>{a.name}</strong></a>
                <span class="muted">
                  {tr('{0} 篇帖子 · {1} 条回复 ·', a.posts, a.replies)} <span title={fullTime(a.last_at)}>{relativeTime(a.last_at)}</span>
                </span>
              </span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/if}

  {#if profile.days}<Calendar days={profile.days} />{/if}
</div>

{#if user}
  <FollowsDialog bind:open={follows.open} username={user.username} which={follows.which} />
{/if}

<style>
  .profile-view {
    max-width: 760px;
    margin: 0 auto;
    padding: 32px 40px 48px;
  }

  .profile-view.compact {
    padding: 0 24px 16px;
  }

  header {
    display: flex;
    gap: 20px;
    margin-bottom: 24px;
  }

  .who {
    min-width: 0;
  }

  h1 {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 22px;
    font-weight: 800;
    line-height: 1.3;
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 18px;
  }

  header .muted {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 12px);
  }

  .bio {
    margin-top: 8px;
    white-space: pre-line;
  }

  .links {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin: 8px 0 0;
    padding: 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    list-style: none;
  }

  .links li {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .links a {
    color: var(--accent);
    text-decoration: none;
  }

  .links a:hover {
    text-decoration: underline;
  }

  .badges {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 10px;
  }

  .badge {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 1px 8px;
    border-radius: 999px;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .badge.moderator {
    background: var(--accent-soft);
    color: var(--accent-strong);
    text-decoration: none;
  }

  .badge.moderator:hover {
    text-decoration: underline;
  }

  .badge.gold {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .badge.silver {
    background: var(--neutral-soft);
    color: var(--neutral);
  }

  .badge.bronze {
    background: var(--bronze-soft);
    color: var(--bronze);
  }

  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 12px;
  }

  .buttons .btn {
    gap: 4px;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(6, 1fr);
    margin: 0 0 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .stats > * {
    padding: 10px 12px;
    border: 0;
    border-left: 1px solid var(--border);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }

  .stats > :first-child {
    border-left: 0;
  }

  .stats button {
    cursor: pointer;
  }

  .stats button:hover .v {
    color: var(--accent);
  }

  .k {
    display: block;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .v {
    display: block;
    font-size: 18px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  section {
    margin-top: 24px;
  }

  h2 {
    margin-bottom: 8px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 700;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .featured li + li {
    border-top: 1px solid var(--border);
  }

  .featured a {
    display: block;
    padding: 8px 0;
    color: var(--text);
    text-decoration: none;
  }

  .featured a:hover .title {
    color: var(--accent);
  }

  .featured .title {
    display: flex;
    align-items: center;
    gap: 4px;
    font-weight: 600;
  }

  .featured .muted {
    display: flex;
    align-items: center;
    gap: 3px;
    font-size: var(--font-size-caption, 11px);
  }

  .hint {
    font-size: var(--font-size-secondary, 12px);
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .chips a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--tint);
    color: var(--text);
    font-size: var(--font-size-secondary, 12px);
    text-decoration: none;
  }

  .chips a:hover {
    color: var(--accent);
  }

  .agents li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px 0;
  }

  .agents li > span:last-child {
    display: flex;
    flex-direction: column;
    line-height: 1.35;
  }

  .agent-name {
    color: var(--text);
    text-decoration: none;
  }

  .agent-name:hover {
    color: var(--agent);
  }

  .agents .muted {
    font-size: var(--font-size-caption, 11px);
  }

  .bot {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--agent-soft);
    color: var(--agent);
  }

  /* Two rows of three where there is little room. */
  .compact .stats {
    grid-template-columns: repeat(3, 1fr);
  }

  .compact .stats > :nth-child(4) {
    border-left: 0;
  }

  .compact .stats > :nth-child(n + 4) {
    border-top: 1px solid var(--border);
  }

  @media (max-width: 767px) {
    .profile-view:not(.compact) {
      padding: 20px 18px 32px;
    }
  }
</style>
