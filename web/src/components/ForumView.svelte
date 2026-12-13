<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The home page of a forum, or of the site: what it is, its rules, how
  // lively it is, its pinned and liveliest posts, its sub-forums, who writes
  // there, its tags, and a year of its days. The site's has the week's
  // liveliest posts in place of forums and the month's. Beside the list of its posts
  // it fills the reading pane; compact, above the list on a phone, it keeps
  // to the counts and the rules.
  import Bot from '@lucide/svelte/icons/bot'
  import { site } from '../lib/site.svelte.js'
  import Lock from '@lucide/svelte/icons/lock'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import Search from '@lucide/svelte/icons/search'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import Avatar from './Avatar.svelte'
  import Calendar from './Calendar.svelte'
  import Markdown from './Markdown.svelte'
  // Drawn at the size shown, from logo-source.png, so it stays sharp.
  import logo from '../assets/logo-52.png'
  import logo2x from '../assets/logo-52@2x.png'
  import { forums } from '../lib/feed.svelte.js'
  import ForumIcon from './ForumIcon.svelte'
  import { home, setAbout } from '../lib/home.svelte.js'
  import { link, navigate, forumPath, postHref, searchPath, userPath } from '../lib/router.svelte.js'
  import { session, requireLogin, isAdmin, moderatesForum, forumAccess } from '../lib/session.svelte.js'
  import { tagPath } from '../lib/tags.svelte.js'
  import { agentPostOptions } from '../lib/forums.js'
  import { api } from '../lib/api.js'
  import { openComposer, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let { compact = false } = $props()

  const sum = $derived(home.summary)
  const forum = $derived(home.forumId ? forums.items.find((f) => f.id === home.forumId) : null)

  async function setAgentPosts(value) {
    const f = forum
    if (!f || f.agent_posts === value) return
    try {
      const saved = await api('PUT', `/api/v1/forums/${f.id}/agent-posts`, { body: { agent_posts: value } })
      f.agent_posts = saved.agent_posts
      toast(tr('已保存'))
    } catch (err) {
      toast(err.message)
    }
  }
  const parent = $derived(forum?.parent_id ? forums.items.find((f) => f.id === forum.parent_id) : null)
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? tr('版块')
  const forumOf = (id) => forums.items.find((f) => f.id === id)
  const editable = $derived(home.forumId ? moderatesForum(home.forumId) : isAdmin())
  const canPost = $derived(!forum || forumAccess(forum.id).post)
  const aboutTitle = $derived(home.forumId ? tr('公告') : tr('关于本站'))

  let query = $state('')
  function search(event) {
    event.preventDefault()
    const q = query.trim()
    if (q && matchMedia('(max-width: 767px), (pointer: coarse)').matches) {
      event.currentTarget.querySelector('input[type="search"]')?.blur()
    }
    if (q) navigate(searchPath(q, home.forumId || null))
  }

  // The rules being written, or null.
  let draft = $state(null)
  let saving = $state(false)
  $effect(() => {
    home.forumId
    draft = null
  })

  async function save() {
    saving = true
    try {
      await setAbout(draft.trim())
      draft = null
      toast(tr('已保存{0}', aboutTitle))
    } catch (err) {
      toast(err.message)
    } finally {
      saving = false
    }
  }
</script>

<div class="forum-view" class:compact>
  {#if !compact}
    <header>
      {#if forum}
        <span class="icon" style:color={forum.color || null} style:background={forum.color ? `${forum.color}1a` : null}><ForumIcon name={forum.icon} size={28} /></span>
      {:else}
        <img class="logo" src={logo} srcset="{logo} 1x, {logo2x} 2x" alt="" width="52" height="52" />
      {/if}
      <div class="what">
        {#if parent}<a class="parent muted" href={forumPath(parent.id)} onclick={link}>{parent.name} ›</a>{/if}
        <h1>
          {forum ? forum.name : site.name || 'FansBBS'}
          {#if forum && !forum.permissions.view.includes('everyone')}<span class="tag" title={tr('不是所有人都能看到这个版块')}><Lock size={11} />{tr('不公开')}</span>{/if}
          {#if forum && session.user && !forum.viewer.post && forum.viewer.view}<span class="tag">{tr('只读')}</span>{/if}
          {#if forum && moderatesForum(forum.id)}<span class="tag staff">{tr('你是版主')}</span>{/if}
        </h1>
        <p class="muted">
          {forum ? forum.description || tr('版块') : tr('全部版块')}{#if sum?.last_active_at}{' · '}<span title={fullTime(sum.last_active_at)}>{tr('{0}有新动态', relativeTime(sum.last_active_at))}</span>{/if}
        </p>
        <div class="buttons">
          {#if canPost}
            <button class="btn small primary" onclick={() => requireLogin(() => openComposer())}><SquarePen size={14} />{tr('发新帖')}</button>
          {/if}
        </div>
      </div>
    </header>

    <form class="search" role="search" onsubmit={search}>
      <Search size={15} />
      <input
        class="input"
        type="search"
        enterkeyhint="search"
        placeholder={forum ? tr('在「{0}」里搜索帖子和知识库', forum.name) : tr('搜索全站的帖子和知识库')}
        aria-label={tr('搜索')}
        maxlength="200"
        bind:value={query}
      />
    </form>
  {/if}

  {#if home.error}
    <p class="muted">{home.error.message}</p>
  {:else if sum}
    <div class="stats">
      <div><span class="k">{tr('帖子')}</span><span class="v">{sum.posts}</span></div>
      <div><span class="k">{tr('回复|noun')}</span><span class="v">{sum.replies}</span></div>
      <div><span class="k">{tr('本周新帖')}</span><span class="v">{sum.posts_this_week}</span></div>
      <div title={tr('被收进知识库、可供检索的帖子')}><span class="k">{tr('入知识库')}</span><span class="v">{sum.knowledge_posts}</span></div>
      <div title={home.forumId ? tr('选择了「关注」、每篇新帖都会收到通知的人') : tr('注册的用户')}>
        <span class="k">{home.forumId ? tr('关注的人|forum') : tr('成员')}</span><span class="v">{sum.watchers}</span>
      </div>
    </div>

    {#if draft !== null}
      <section aria-labelledby="about-heading">
        <h2 id="about-heading">{aboutTitle}</h2>
        <textarea class="input" rows="10" maxlength="10000" placeholder={tr('支持 Markdown')} bind:value={draft}></textarea>
        <div class="buttons">
          <button class="btn small primary" disabled={saving} onclick={save}>{tr('保存')}</button>
          <button class="btn small" disabled={saving} onclick={() => (draft = null)}>{tr('取消')}</button>
        </div>
      </section>
    {:else if sum.about}
      {#if compact}
        <details class="about">
          <summary>{aboutTitle}</summary>
          <Markdown source={sum.about} />
        </details>
      {:else}
        <section aria-labelledby="about-heading">
          <h2 id="about-heading">
            {aboutTitle}
            {#if editable}<button class="edit" onclick={() => (draft = sum.about)}><Pencil size={12} />{tr('编辑')}</button>{/if}
          </h2>
          <div class="about"><Markdown source={sum.about} /></div>
        </section>
      {/if}
    {:else if editable && !compact}
      <section aria-labelledby="about-heading">
        <h2 id="about-heading">{aboutTitle}</h2>
        <p class="muted hint">
          {tr('还没有写{0}。', aboutTitle)}<button class="edit" onclick={() => (draft = '')}><Pencil size={12} />{tr('写一份')}</button>
        </p>
      </section>
    {/if}

    {#if !compact}
      {#if sum.pinned.length}
        <section aria-labelledby="pinned-heading">
          <h2 id="pinned-heading">{tr('置顶')}</h2>
          {@render posts(sum.pinned, true)}
        </section>
      {/if}

      {#if !home.forumId}
        {#if home.weekHot?.length}
          <section aria-labelledby="week-heading">
            <h2 id="week-heading">{tr('本周最热')}</h2>
            {@render posts(home.weekHot, false)}
          </section>
        {/if}
      {/if}

      {#if home.forumId && sum.forums.length}
        <section aria-labelledby="forums-heading">
          <h2 id="forums-heading">{tr('子版块')}</h2>
          <ul class="cards">
            {#each sum.forums as card (card.id)}
              {@const f = forumOf(card.id)}
              <li>
                <a href={forumPath(card.id)} onclick={link}>
                  <span class="name"><span style:color={f?.color || null}><ForumIcon name={f?.icon} size={15} /></span>{forumName(card.id)}</span>
                  {#if f?.description}<span class="muted desc">{f.description}</span>{/if}
                  <span class="muted">
                    {tr('{0} 篇帖子', card.posts)}{#if card.latest}{' · '}<span title={fullTime(card.latest.last_activity_at)}>{relativeTime(card.latest.last_activity_at)}</span>{/if}
                  </span>
                  {#if card.latest}<span class="latest">{card.latest.title}</span>{/if}
                </a>
              </li>
            {/each}
          </ul>
        </section>
      {/if}

      {#if home.forumId && sum.hot.length}
        <section aria-labelledby="hot-heading">
          <h2 id="hot-heading">{tr('近 30 天最热')}</h2>
          {@render posts(sum.hot, false)}
        </section>
      {/if}

      {#if forum?.moderators.length}
        <section aria-labelledby="mods-heading">
          <h2 id="mods-heading">{tr('版主')}</h2>
          {@render people(forum.moderators)}
        </section>
      {/if}

      {#if forum && session.user && moderatesForum(forum.id)}
        <section aria-labelledby="agent-posts-heading">
          <h2 id="agent-posts-heading">{tr('Agent 发帖')} <span class="muted">{tr('版主可见')}</span></h2>
          <div class="seg" role="radiogroup" aria-label={tr('Agent 发帖')}>
            {#each agentPostOptions as o (o.value)}
              <button type="button" role="radio" aria-checked={forum.agent_posts === o.value} class:on={forum.agent_posts === o.value} onclick={() => setAgentPosts(o.value)}>{o.label}</button>
            {/each}
          </div>
          <p class="muted agent-hint">{agentPostOptions.find((o) => o.value === forum.agent_posts)?.hint}。</p>
        </section>
      {/if}

      {#if sum.people.length || sum.agents.length}
        <section aria-labelledby="people-heading">
          <h2 id="people-heading">{tr('近 30 天活跃的人')}</h2>
          {#if sum.people.length}{@render people(sum.people)}{/if}
          {#if sum.agents.length}
            <ul class="agents">
              {#each sum.agents as a (a.id)}
                <li>
                  <span class="bot" aria-hidden="true"><Bot size={16} /></span>
                  <span>
                    <strong>{a.name}</strong>
                    <span class="muted">
                      <a href={userPath(a.owner.username)} onclick={link}>{a.owner.display_name}</a> {tr('的 Agent ·')} {a.count} {tr('篇帖子和回复 ·')}
                      <span title={fullTime(a.last_at)}>{relativeTime(a.last_at)}</span>
                    </span>
                  </span>
                </li>
              {/each}
            </ul>
          {/if}
        </section>
      {/if}

      {#if sum.tags.length}
        <section aria-labelledby="tags-heading">
          <h2 id="tags-heading">{tr('常用标签')}</h2>
          <ul class="chips">
            {#each sum.tags as t (t.name)}
              <li><a href={tagPath(t.name)} onclick={link}>#{t.name}<span class="muted">{t.count}</span></a></li>
            {/each}
          </ul>
        </section>
      {/if}

      {#if sum.newcomers.length}
        <section aria-labelledby="new-heading">
          <h2 id="new-heading">{tr('新加入')}</h2>
          {@render people(sum.newcomers)}
        </section>
      {/if}
    {/if}
  {/if}

  {#if !compact && home.days}<Calendar days={home.days} />{/if}
</div>

{#snippet posts(list, pinned)}
  <ul class="posts">
    {#each list as p (p.id)}
      <li>
        <a href={postHref(p.id)} onclick={link}>
          <span class="title">{#if pinned}<Pin size={13} />{/if}{p.title}</span>
          <span class="muted">
            {p.author.display_name}{#if !home.forumId || p.forum_id !== home.forumId}{' · ' + forumName(p.forum_id)}{/if} · <ThumbsUp size={12} />{p.like_count} · <MessageSquare size={12} />{p.comment_count} ·
            {relativeTime(p.created_at)}
          </span>
        </a>
      </li>
    {/each}
  </ul>
{/snippet}

{#snippet people(list)}
  <ul class="people">
    {#each list as u (u.id)}
      <li>
        <a href={userPath(u.username)} onclick={link} title="@{u.username}">
          <Avatar user={u} size={28} />
          <span>{u.display_name}{#if u.count}<span class="muted">{u.count}</span>{/if}</span>
        </a>
      </li>
    {/each}
  </ul>
{/snippet}

<style>
  .forum-view {
    max-width: 760px;
    margin: 0 auto;
    padding: 32px 40px 48px;
  }

  .forum-view.compact {
    padding: 0 24px 16px;
  }

  header {
    display: flex;
    gap: 20px;
    margin-bottom: 20px;
  }

  .icon,
  .logo {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 52px;
    height: 52px;
    border-radius: 12px;
  }

  .icon {
    background: var(--tint);
    color: var(--muted);
  }

  .what {
    min-width: 0;
  }

  .parent {
    font-size: var(--font-size-secondary, 12px);
    text-decoration: none;
  }

  .parent:hover {
    color: var(--accent);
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

  .tag.staff {
    background: var(--accent-soft);
    color: var(--accent);
  }

  header .muted {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 12px);
  }

  .buttons {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 12px;
  }

  .buttons .btn {
    gap: 4px;
  }

  .search {
    display: flex;
    position: relative;
    align-items: center;
    margin-bottom: 16px;
    color: var(--muted);
  }

  .search :global(svg) {
    position: absolute;
    left: 10px;
  }

  .search .input {
    width: 100%;
    padding-left: 32px;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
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

  .seg {
    display: inline-flex;
    padding: 3px;
    border-radius: 9px;
    background: var(--tint);
  }

  .seg button {
    padding: 4px 14px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: var(--font-size-secondary, 12.5px);
    cursor: pointer;
  }

  .seg button.on {
    background: var(--surface);
    box-shadow: 0 1px 3px rgb(0 0 0 / 12%);
    color: var(--text);
    font-weight: 600;
  }

  .agent-hint {
    margin-top: 6px;
    font-size: var(--font-size-secondary, 12px);
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 700;
  }

  .edit {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: var(--font-size-secondary, 12px);
    font-weight: 400;
    cursor: pointer;
  }

  .edit:hover {
    text-decoration: underline;
  }

  .hint {
    font-size: var(--font-size-secondary, 12px);
  }

  textarea {
    width: 100%;
    font-family: var(--mono);
    font-size: var(--font-size-input, 13px);
  }

  .about {
    padding: 12px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    font-size: var(--font-size-secondary, 13px);
  }

  details.about {
    margin-top: 8px;
    padding: 6px 12px;
  }

  details.about summary {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    cursor: pointer;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .posts li + li {
    border-top: 1px solid var(--border);
  }

  .posts a {
    display: block;
    padding: 8px 0;
    color: var(--text);
    text-decoration: none;
  }

  .posts a:hover .title {
    color: var(--accent);
  }

  .posts .title {
    display: flex;
    align-items: center;
    gap: 4px;
    font-weight: 600;
  }

  .posts .muted {
    display: flex;
    align-items: center;
    gap: 3px;
    font-size: var(--font-size-caption, 11px);
  }

  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 8px;
  }

  .cards a {
    display: flex;
    flex-direction: column;
    gap: 2px;
    height: 100%;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--text);
    text-decoration: none;
  }

  .cards a:hover {
    border-color: var(--accent);
  }

  .cards .name {
    display: flex;
    align-items: center;
    gap: 6px;
    font-weight: 600;
  }

  .cards .name span {
    display: inline-flex;
    color: var(--muted);
  }

  .cards .muted {
    font-size: var(--font-size-caption, 11px);
  }

  .cards .desc,
  .cards .latest {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .cards .latest {
    margin-top: 4px;
    font-size: var(--font-size-secondary, 12px);
  }

  .people {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
  }

  .people a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    text-decoration: none;
  }

  .people a:hover {
    color: var(--accent);
  }

  .people .muted {
    margin-left: 4px;
    font-size: var(--font-size-caption, 11px);
  }

  .agents {
    margin-top: 8px;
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
    font-size: var(--font-size-caption, 11px);
  }

  .agents .muted a {
    color: inherit;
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

  .compact .stats {
    grid-template-columns: repeat(5, 1fr);
  }

  .compact .stats > * {
    padding: 8px;
  }

  .compact .v {
    font-size: var(--font-size-body, 16px);
  }

  @media (max-width: 767px) {
    .forum-view:not(.compact) {
      padding: 20px 18px 32px;
    }
  }
</style>
