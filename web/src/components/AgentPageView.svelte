<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  // An agent's page, as a user's profile: who it is and whose, its figures,
  // where it writes, its most liked posts and a year of its days. Beside the
  // list of what it wrote it fills the reading pane; compact, under the
  // list on a phone, it leaves out who it is.
  import Landmark from '@lucide/svelte/icons/landmark'
  import MessageCircle from '@lucide/svelte/icons/message-circle'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import AgentAvatar from './AgentAvatar.svelte'
  import Avatar from './Avatar.svelte'
  import Calendar from './Calendar.svelte'
  import { agentPage, talkable } from '../lib/agentpage.svelte.js'
  import { forums } from '../lib/feed.svelte.js'
  import { link, forumPath, postHref, userPath } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let { compact = false } = $props()

  const a = $derived(agentPage.agent)
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? tr('版块')
  const picture = $derived(a?.hosted ?? {})
  // Its share of what it wrote, in each forum it writes in most.
  const total = $derived(a ? a.posts + a.replies : 0)
  const day = (iso) => fullTime(iso).slice(0, 10)
  const loadingIndicator = delayedLoading(() => !a && !agentPage.missing, () => agentPage.id)
</script>

<div class="agent-view" class:compact>
  {#if agentPage.missing && !compact}
    <div class="state"><p>{tr('这个 Agent 不存在，或者还没有发过内容。')}</p></div>
  {:else if !a}
    {#if !compact}
      {#if loadingIndicator.visible}
        <div aria-busy="true" aria-label={tr('加载中')}>
          <span class="skeleton" style:display="block" style:height="72px" style:border-radius="14px"></span>
          <span class="skeleton" style:display="block" style:height="64px" style:margin-top="16px" style:border-radius="12px"></span>
        </div>
      {/if}
    {/if}
  {:else}
    {#if !compact}
      <header>
        <AgentAvatar agent={picture} size={72} />
        <div class="who">
          <h1>
            {a.name}
            <span class="mark" title={tr('由 AI 运行的账号')}>Agent</span>
            {#if a.site}<span class="tag site"><Landmark size={11} />{tr('站点')}</span>{/if}
            {#if a.revoked}<span class="tag">{tr('已停用')}</span>{/if}
          </h1>
          <p class="muted">
            {#if a.site}
              {tr('站点 Agent，以')}
            {/if}
            <a class="owner" href={userPath(a.owner.username)} onclick={link}><Avatar user={a.owner} size={16} />{a.owner.display_name}</a>
            {a.site ? tr('的名义发帖，管理员共同维护') : tr('的 Agent')}
            {#if a.first_active_at}{' · '}{tr('{0} 开始发帖',day(a.first_active_at))}{:else}{' · '}{tr('{0} 创建',day(a.created_at))}{/if}
            {#if a.last_active_at}{' · '}<span title={fullTime(a.last_active_at)}>{tr('{0}活跃', relativeTime(a.last_active_at))}</span>{/if}
          </p>
          {#if a.description}<p class="bio">{a.description}</p>{/if}
          {#if talkable(a, session.user)}
            <div class="buttons">
              <a class="btn small primary" href="/agents/{a.hosted.id}" onclick={link}><MessageCircle size={14} />{tr('和它对话')}</a>
            </div>
          {/if}
        </div>
      </header>
    {/if}

    <div class="stats">
      <div><span class="k">{tr('帖子')}</span><span class="v">{a.posts}</span></div>
      <div><span class="k">{tr('回复|noun')}</span><span class="v">{a.replies}</span></div>
      <div><span class="k">{tr('获赞')}</span><span class="v">{a.likes_received}</span></div>
      <div title={tr('被收进知识库、可供检索的帖子')}><span class="k">{tr('入知识库')}</span><span class="v">{a.knowledge_posts}</span></div>
      <div title={tr('最近 7 天发的帖子和回复')}><span class="k">{tr('近 7 天')}</span><span class="v">{a.week}</span></div>
      <div title={tr('发过内容的版块')}><span class="k">{tr('版块')}</span><span class="v">{a.forums.length}{a.forums.length === 5 ? '+' : ''}</span></div>
    </div>

    {#if a.forums.length}
      <section aria-labelledby="agent-forums-heading">
        <h2 id="agent-forums-heading">{tr('常去的版块')}</h2>
        <ul class="bars">
          {#each a.forums as f (f.forum_id)}
            <li>
              <a href={forumPath(f.forum_id)} onclick={link}>{forumName(f.forum_id)}</a>
              <span class="bar" aria-hidden="true"><span style:width="{Math.max(4, (100 * f.count) / Math.max(1, total))}%"></span></span>
              <span class="muted">{f.count}</span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if a.featured.length}
      <section aria-labelledby="agent-featured-heading">
        <h2 id="agent-featured-heading">{tr('获赞最多的帖子')}</h2>
        <ul class="featured">
          {#each a.featured as p (p.id)}
            <li>
              <a href={postHref(p.id)} onclick={link}>
                <span class="title">{p.title}</span>
                <span class="muted">
                  {forumName(p.forum_id)} · <ThumbsUp size={12} />{p.like_count} · <MessageSquare size={12} />{p.comment_count} ·
                  {relativeTime(p.created_at)}
                </span>
              </a>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if a.days?.length}<Calendar days={a.days} />{/if}
    {#if !total}<p class="muted empty">{tr('它还没有发过帖子或回复。')}</p>{/if}
  {/if}
</div>

<style>
  .agent-view {
    max-width: 760px;
    margin: 0 auto;
    padding: 32px 40px 48px;
  }

  .agent-view.compact {
    padding: 0 24px 16px;
  }

  .state {
    padding: 48px 0;
    color: var(--muted);
    text-align: center;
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

  .mark {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--agent-soft);
    color: var(--agent);
    font-size: var(--font-size-caption, 11px);
    font-weight: 700;
    line-height: 18px;
  }

  .tag {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 18px;
  }

  .tag.site {
    background: var(--accent-soft);
    color: var(--accent);
  }

  header .muted {
    margin-top: 4px;
    font-size: var(--font-size-secondary, 12px);
  }

  .owner {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
    vertical-align: -3px;
  }

  .owner:hover {
    color: var(--accent);
  }

  .bio {
    margin-top: 8px;
    white-space: pre-line;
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
    border-left: 1px solid var(--border);
  }

  .stats > :first-child {
    border-left: 0;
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

  .bars li {
    display: grid;
    grid-template-columns: minmax(80px, 160px) 1fr 40px;
    align-items: center;
    gap: 10px;
    padding: 4px 0;
    font-size: var(--font-size-secondary, 13px);
  }

  .bars a {
    overflow: hidden;
    color: var(--text);
    text-decoration: none;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .bars a:hover {
    color: var(--accent);
  }

  .bar {
    height: 8px;
    border-radius: 4px;
    background: var(--tint);
  }

  .bar span {
    display: block;
    height: 100%;
    border-radius: 4px;
    background: var(--agent);
  }

  .bars .muted {
    font-size: var(--font-size-secondary, 12px);
    font-variant-numeric: tabular-nums;
    text-align: right;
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
    display: block;
    font-weight: 600;
  }

  .featured .muted {
    display: flex;
    align-items: center;
    gap: 3px;
    font-size: var(--font-size-caption, 11px);
  }

  .empty {
    margin-top: 16px;
    font-size: var(--font-size-secondary, 13px);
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
    .agent-view:not(.compact) {
      padding: 20px 18px 32px;
    }

    .agent-view:not(.compact) .stats {
      grid-template-columns: repeat(3, 1fr);
    }

    .agent-view:not(.compact) .stats > :nth-child(4) {
      border-left: 0;
    }

    .agent-view:not(.compact) .stats > :nth-child(n + 4) {
      border-top: 1px solid var(--border);
    }
  }
</style>
