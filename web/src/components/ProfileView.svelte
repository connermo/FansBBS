<script>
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
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import UserCheck from '@lucide/svelte/icons/user-check'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import Avatar from './Avatar.svelte'
  import FollowsDialog from './FollowsDialog.svelte'
  import { forums } from '../lib/feed.svelte.js'
  import { calendarWeeks, level } from '../lib/calendar.js'
  import { profile, setFollow } from '../lib/profile.svelte.js'
  import { link, forumPath, postHref } from '../lib/router.svelte.js'
  import { session, requireLogin } from '../lib/session.svelte.js'
  import { openMessage, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let { compact = false } = $props()

  const tierNames = { gold: '金', silver: '银', bronze: '铜' }
  const user = $derived(profile.user)
  const sum = $derived(profile.summary)
  const self = $derived(!!session.user && !!user && session.user.id === user.id)
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? '版块'
  const host = (url) => {
    try {
      return new URL(url).host
    } catch {
      return url
    }
  }

  const calendar = $derived(profile.days ? calendarWeeks(profile.days) : null)
  const cell = 11
  const gap = 3
  const weekdays = ['一', '', '三', '', '五', '', '']

  // Where the calendar is wider than the room for it, today is in sight.
  function latest(node) {
    node.scrollLeft = node.scrollWidth
  }

  let follows = $state({ open: false, which: 'followers' })
  let following = $state(false)

  async function follow() {
    if (following) return
    following = true
    try {
      const on = !sum.followed
      await setFollow(on)
      toast(on ? `已关注 ${user.display_name}，有新帖时会通知你` : '已取消关注')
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
      <Avatar {user} size={72} />
      <div class="who">
        <h1>
          {user.display_name}
          {#if user.role !== 'user'}<span class="tag staff">{user.role === 'admin' ? '管理员' : '版主'}</span>{/if}
          <span class="tag" title="信任等级随参与自动提升，也可由管理员设置">信任 {user.trust_level} 级</span>
        </h1>
        <p class="muted">
          @{user.username} · {fullTime(user.created_at).slice(0, 10)} 加入{#if sum?.last_active_at}
            · <span title={fullTime(sum.last_active_at)}>{relativeTime(sum.last_active_at)}活跃</span>{/if}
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
        {#if profile.badges.length}
          <div class="badges" aria-label="勋章">
            {#each profile.badges as badge (badge.id)}
              <span class="badge {badge.tier}" title="{tierNames[badge.tier]}牌勋章：{badge.description}{badge.reason ? `（${badge.reason}）` : ''}"
                ><Award size={12} />{badge.name}</span
              >
            {/each}
          </div>
        {/if}
        <div class="buttons">
          {#if self}
            <a class="btn small" href="/settings/profile" onclick={link}><Settings size={14} />编辑资料</a>
          {:else if sum}
            <button class="btn small" class:primary={!sum.followed} disabled={following} onclick={() => requireLogin(follow)}>
              {#if sum.followed}<UserCheck size={14} />已关注{:else}<UserPlus size={14} />关注{/if}
            </button>
            {#if session.user}
              <button class="btn small" onclick={() => openMessage([user.username])}><Mail size={14} />发私信</button>
            {/if}
          {/if}
        </div>
      </div>
    </header>
  {/if}

  {#if sum}
    <div class="stats">
      <div><span class="k">帖子</span><span class="v">{sum.posts}</span></div>
      <div><span class="k">回复</span><span class="v">{sum.replies}</span></div>
      <div><span class="k">获赞</span><span class="v">{sum.likes_received}</span></div>
      <div title="被收进知识库、可供检索的帖子"><span class="k">入知识库</span><span class="v">{sum.knowledge_posts}</span></div>
      <button type="button" onclick={() => (follows = { open: true, which: 'followers' })}>
        <span class="k">关注者</span><span class="v">{sum.followers}</span>
      </button>
      <button type="button" onclick={() => (follows = { open: true, which: 'following' })}>
        <span class="k">正在关注</span><span class="v">{sum.following}</span>
      </button>
    </div>

    {#if sum.featured.length || self}
      <section aria-labelledby="featured-heading">
        <h2 id="featured-heading">{sum.featured[0]?.pinned ? '置顶的帖子' : '获赞最多的帖子'}</h2>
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
          <p class="muted hint">在自己帖子的「更多操作」菜单里选「置顶到个人主页」，最多三篇。</p>
        {/if}
      </section>
    {/if}

    {#if sum.forums.length}
      <section aria-labelledby="forums-heading">
        <h2 id="forums-heading">常去的版块</h2>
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
                <strong>{a.name}</strong>
                <span class="muted">
                  {a.posts} 篇帖子 · {a.replies} 条回复 · <span title={fullTime(a.last_at)}>{relativeTime(a.last_at)}</span>
                </span>
              </span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/if}

  {#if calendar}
    <section aria-labelledby="calendar-heading">
      <h2 id="calendar-heading">过去一年 <span class="muted">{calendar.total} 篇帖子和回复</span></h2>
      <div class="calendar" use:latest>
        <svg
          viewBox="0 0 {20 + calendar.weeks.length * (cell + gap)} {16 + 7 * (cell + gap)}"
          role="img"
          aria-label="过去一年每天发帖和回复的数量"
        >
          {#each calendar.months as m (m.week)}
            <text x={20 + m.week * (cell + gap)} y="10" class="label">{m.month}月</text>
          {/each}
          {#each weekdays as name, d (d)}
            {#if name}<text x="0" y={16 + d * (cell + gap) + cell - 2} class="label">{name}</text>{/if}
          {/each}
          {#each calendar.weeks as week, w (w)}
            {#each week as day, d (d)}
              {#if day}
                <rect
                  x={20 + w * (cell + gap)}
                  y={16 + d * (cell + gap)}
                  width={cell}
                  height={cell}
                  rx="2"
                  class="l{level(day.count, calendar.max)}"
                >
                  <title>{day.date}：{day.count ? `${day.count} 篇帖子和回复` : '没有发言'}</title>
                </rect>
              {/if}
            {/each}
          {/each}
        </svg>
      </div>
    </section>
  {/if}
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
    font-size: 11px;
    font-weight: 600;
    line-height: 18px;
  }

  .tag.staff {
    background: var(--accent-soft);
    color: var(--accent);
  }

  header .muted {
    margin-top: 2px;
    font-size: 12px;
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
    font-size: 12px;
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
    font-size: 11px;
    font-weight: 600;
  }

  .badge.gold {
    background: #fbefd5;
    color: #7a5200;
  }

  .badge.silver {
    background: #e9ecef;
    color: #495057;
  }

  .badge.bronze {
    background: #f6e3d4;
    color: #8a4b1f;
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
    font-size: 11px;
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
    font-size: 13px;
    font-weight: 700;
  }

  h2 .muted {
    margin-left: 6px;
    font-size: 12px;
    font-weight: 400;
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
    font-size: 11px;
  }

  .hint {
    font-size: 12px;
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
    font-size: 12px;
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

  .agents .muted {
    font-size: 11px;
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

  .calendar {
    overflow-x: auto;
  }

  svg {
    display: block;
    width: 100%;
    max-width: 760px;
    min-width: 480px;
  }

  .label {
    fill: var(--muted);
    font-size: 9px;
  }

  rect {
    fill: #ebe8e1;
  }

  rect.l1 {
    fill: #c6dfcb;
  }

  rect.l2 {
    fill: #8fc39a;
  }

  rect.l3 {
    fill: #4e9a5f;
  }

  rect.l4 {
    fill: #2c6e3b;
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
