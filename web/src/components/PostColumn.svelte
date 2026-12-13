<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Tabs from './Tabs.svelte'
  import { plainText } from '../lib/agents.svelte.js'
  import ForumListHeader from './ForumListHeader.svelte'
  import Award from '@lucide/svelte/icons/award'
  import Mail from '@lucide/svelte/icons/mail'
  import Check from '@lucide/svelte/icons/check'
  import ArrowUpDown from '@lucide/svelte/icons/arrow-up-down'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Menu from '@lucide/svelte/icons/menu'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pin from '@lucide/svelte/icons/pin'
  import Search from '@lucide/svelte/icons/search'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import ThumbsUp from '@lucide/svelte/icons/thumbs-up'
  import X from '@lucide/svelte/icons/x'
  import { untrack, tick, onMount } from 'svelte'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import { fade } from 'svelte/transition'
  import { flip } from 'svelte/animate'
  import Avatar from './Avatar.svelte'
  import PostPicture from './PostPicture.svelte'
  import Byline from './Byline.svelte'
  import WatchMenu from './WatchMenu.svelte'
  import ActivityList from './ActivityList.svelte'
  import ProfileView from './ProfileView.svelte'
  import ForumView from './ForumView.svelte'
  import { loadHome } from '../lib/home.svelte.js'
  import UserCheck from '@lucide/svelte/icons/user-check'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import { profile, loadProfile, setFollow } from '../lib/profile.svelte.js'
  import { unreadIn } from '../lib/forums.js'
  import { tags, loadTags, tagPath } from '../lib/tags.svelte.js'
  import { api } from '../lib/api.js'
  import {
    forums,
    feed,
    prefs,
    sorts,
    periods,
    setSort,
    setPeriod,
    setFilter,
    sortable,
    loadFeed,
    loadMore,
    refreshFeed,
    setFeedScroll,
    unread,
    markAllRead,
    undoReadAll,
    watches,
    watchForum,
  } from '../lib/feed.svelte.js'
  import { route, nav, link, navigate, forumPath, postHref, listHref, searchPath, userPath } from '../lib/router.svelte.js'
  import { session, requireLogin, openAuth } from '../lib/session.svelte.js'
  import { ui, composer, openComposer, openMessage, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const postForumName = (post) => forums.items.find((forum) => forum.id === post.forum_id)?.name ?? tr('板块 #{0}', post.forum_id)

  const loadingIndicator = delayedLoading(() => feed.loading, () => feed.key)
  let scroller = $state()
  // Scroll events already supply the user's position. Reading scrollTop in
  // a pre-effect would force layout even on the untouched initial page.
  let observedScroll = 0
  let observedKey = null
  function listScrolled() {
    const key = scroller?.querySelector('ul[data-feed-key]')?.dataset.feedKey
    if (key !== String(feed.key)) return
    observedKey = feed.key
    observedScroll = scroller.scrollTop
    setFeedScroll(observedScroll)
  }
  let reducedMotion = $state(true)
  onMount(() => {
    const media = matchMedia('(prefers-reduced-motion: reduce)')
    const motion = () => reducedMotion = media.matches
    motion()
    media.addEventListener('change', motion)
    return () => {
      media.removeEventListener('change', motion)
    }
  })

  // Anchor the visible row as new posts arrive above it. offsetTop is
  // unaffected by FLIP transforms, unlike getBoundingClientRect after tick.
  $effect.pre(() => {
    feed.items.map((p) => p.id).join(',')
    const current = feed.key
    untrack(() => {
      if (!scroller || observedKey !== current || observedScroll < 1 || scroller.querySelector('ul[data-feed-key]')?.dataset.feedKey !== String(current)) return
      const top = scroller.getBoundingClientRect().top
      const row = [...scroller.querySelectorAll('[data-post-id]')].find((el) => el.getBoundingClientRect().bottom > top)
      if (!row) return
      const id = row.dataset.postId
      const offset = row.offsetTop
      const scroll = scroller.scrollTop
      tick().then(() => {
        if (feed.key !== current) return
        const now = scroller?.querySelector(`[data-post-id="${id}"]`)
        if (now) scroller.scrollTop = scroll + now.offsetTop - offset
      })
    })
  })
  let sorting = $state(false)
  let query = $state(route.q)
  // The list the visitor searched from, to return to when the search is cleared.
  let beforeSearch = $state('/')
  const tierNames = $derived({ gold: tr('金'), silver: tr('银'), bronze: tr('铜') })
  const badges = $derived(profile.badges)

  const forum = $derived(forums.items.find((f) => f.id === route.forumId))
  // On a user's page: their posts, their replies, what was liked most, or
  // everything they posted and replied.
  let userTab = $state('posts')
  const userTabs = $derived([
    ['posts', tr('帖子')],
    ['replies', tr('回复|noun')],
    ['liked', tr('获赞')],
    ['activity', tr('动态')],
  ])
  $effect(() => {
    route.username
    userTab = 'posts'
  })
  // Opening a tag brings its count in the forum column up to date.
  $effect(() => {
    if (route.kind === 'tag' && route.tag) loadTags({ again: true })
  })
  const forumLevels = $derived([
    ['watching', tr('关注|watch'), tr('每篇新帖和每条回复都通知你')],
    ['normal', tr('普通'), tr('只在有人回复你、引用或提到你时通知')],
    ['muted', tr('静音'), tr('不通知，帖子也不计入未读')],
  ])
  const profileName = $derived(
    profile.user?.username === route.username
      ? profile.user.display_name
      : session.user?.username === route.username
        ? session.user.display_name
        : route.username,
  )
  const title = $derived(
    {
      all: tr('首页'),
      forum: forum?.name ?? tr('版块'),
      bookmarks: tr('我的收藏'),
      following: tr('关注的人'),
      search: tr('搜索结果'),
      user: profileName ? tr('{0} 的主页', profileName) : tr('用户的主页'),
      tag: '#' + route.tag,
    }[route.kind],
  )
  // One line under the title, always there so the header keeps its height.
  const subtitle = $derived.by(() => {
    if (unreadHere > 0) return tr('{0} 篇未读', unreadHere)
    switch (route.kind) {
      case 'forum':
        // Its moderators follow, as links.
        return forum?.description || (forum?.moderators?.length ? '' : tr('版块'))
      case 'bookmarks':
        return tr('你收藏的帖子')
      case 'following':
        return tr('你关注的人发的帖子，最新的在前')
      case 'user':
        return '@' + route.username
      case 'tag':
        return tags.items.find((t) => t.name.toLowerCase() === route.tag.toLowerCase())?.description || tr('标签')
      case 'search':
        if (!route.q) return tr('搜索帖子和知识库')
        if (route.forumId) {
          const where = tr('在「{0}」里', forums.items.find((f) => f.id === route.forumId)?.name ?? tr('版块'))
          return feed.loading || feed.error ? tr('{0}搜索“{1}”', where, route.q) : tr('{0}搜索“{1}”，找到 {2} 篇帖子', where, route.q, feed.items.length)
        }
        return feed.loading || feed.error ? `“${route.q}”` : tr('“{0}” 找到 {1} 篇帖子', route.q, feed.items.length)
      default:
        return tr('全部版块')
    }
  })
  const hasHome = $derived(route.kind === 'user' || route.kind === 'forum' || route.kind === 'all')
  // A new post being written is shown at the top of the list.
  const drafting = $derived(composer.open && !composer.post)
  const hasDraft = $derived(drafting || !!composer.draft)
  const needsLogin = $derived((route.kind === 'bookmarks' || route.kind === 'following') && !session.user)
  const missing = $derived(feed.error?.status === 404 || (route.kind === 'user' && profile.missing))
  const unreadHere = $derived(
    route.kind === 'forum' ? (forum ? unreadIn(forum, forums.items, unread.forums) : 0) : route.kind === 'all' ? unread.total : 0,
  )
  // Showing only posts the visitor has not read.
  const onlyUnread = $derived(sortable(route.kind) && !!session.user && prefs.filter === 'unread')

  // What the list shows. Logging in or out reloads it, because each post
  // carries the visitor's own state.
  const key = $derived(
    [
      route.kind,
      route.forumId,
      route.username,
      route.tag,
      route.q,
      sortable(route.kind) ? prefs.sort : '',
      sortable(route.kind) && prefs.sort === 'hot' ? prefs.period : '',
      onlyUnread,
      session.user?.id ?? 0,
      session.user?.role ?? '',
    ].join('|'),
  )

  $effect(() => {
    key
    nav.refresh
    const wait = needsLogin
    untrack(() => {
      if (wait) return
      if (scroller?.querySelector('ul[data-feed-key]')?.dataset.feedKey === String(feed.key)) setFeedScroll(scroller.scrollTop)
      loadFeed(key, {
        kind: route.kind,
        forumId: route.forumId,
        username: route.username,
        tag: route.tag,
        q: route.q,
        sort: prefs.sort,
        period: prefs.period,
        unread: onlyUnread,
      })
      const top = feed.scrollTop
      const current = key
      tick().then(() => {
        // A no-op initial scroll still forces the browser to lay out the page.
        if (feed.key === current && (top > 0 || observedScroll > 0)) scroller?.scrollTo(0, top)
      })
    })
  })

  $effect(() => {
    query = route.q
  })

  // What a profile counts depends on who looks.
  $effect(() => {
    const username = route.kind === 'user' ? route.username : null
    session.user?.id
    untrack(() => loadProfile(username))
  })

  // So does what a forum's home, or the site's, counts.
  $effect(() => {
    const forumId = route.kind === 'forum' ? route.forumId : route.kind === 'all' ? 0 : null
    session.user?.id
    session.user?.role
    untrack(() => loadHome(forumId))
  })

  let following = $state(false)

  async function follow() {
    if (following) return
    following = true
    try {
      const on = !profile.summary.followed
      await setFollow(on)
      toast(on ? tr('已关注 {0}，有新帖时会通知你', profile.user.display_name) : tr('已取消关注'))
    } catch (err) {
      toast(err.message)
    } finally {
      following = false
    }
  }

  function search(event) {
    event.preventDefault()
    const q = query.trim()
    if (q && matchMedia('(max-width: 767px), (pointer: coarse)').matches) {
      event.currentTarget.querySelector('input[type="search"]')?.blur()
    }
    if (!q) return
    if (route.kind !== 'search') beforeSearch = location.pathname.replace(/\/p\/\d+$/, '') || '/'
    // A search within a forum stays in it.
    navigate(searchPath(q, route.kind === 'search' ? route.forumId : null))
  }

  async function readAll() {
    const where = route.kind === 'forum' ? tr('「{0}」里', forum?.name ?? tr('版块')) : tr('所有版块的')
    try {
      const done = await markAllRead(route.forumId)
      toast(tr('已将{0} {1} 篇帖子标为已读', where, done.marked), {
        label: tr('撤销'),
        run: async () => {
          try {
            await undoReadAll(done)
            toast(tr('已撤销'))
          } catch (err) {
            toast(err.message)
          }
        },
      })
    } catch (err) {
      toast(err.message)
    }
  }

  // Loads the next page when the end of the list scrolls into view.
  function nearEnd(node) {
    const observer = new IntersectionObserver((entries) => entries[0].isIntersecting && loadMore(), {
      root: scroller,
      rootMargin: '300px',
    })
    observer.observe(node)
    return { destroy: () => observer.disconnect() }
  }
</script>

<svelte:window onclick={() => (sorting = false)} onkeydown={(event) => event.key === 'Escape' && (sorting = false)} />

{#snippet sortControl()}
      <div class="sort">
        <button
          class="icon-btn"
          class:active={sorting}
          aria-label={tr('排序')}
          title="{tr('排序：')}{sorts.find(([value]) => value === prefs.sort)?.[1]()}"
          aria-haspopup="menu"
          aria-expanded={sorting}
          onclick={(event) => {
            event.stopPropagation()
            sorting = !sorting
          }}
        >
          <ArrowUpDown size={18} />
        </button>
        {#if sorting}
          <div class="menu" role="menu" aria-label={tr('排序')}>
            {#each sorts as [value, label]}
              <button role="menuitemradio" aria-checked={prefs.sort === value} onclick={() => setSort(value)}>
                <span class="check">{#if prefs.sort === value}<Check size={15} />{/if}</span>{label()}
              </button>
            {/each}
            {#if prefs.sort === 'hot'}
              <div class="sep" role="separator"></div>
              {#each periods as [value, label]}
                <button role="menuitemradio" aria-checked={prefs.period === value} onclick={() => setPeriod(value)}>
                  <span class="check">{#if prefs.period === value}<Check size={15} />{/if}</span>{label()}
                </button>
              {/each}
            {/if}
            {#if session.user}
              <div class="sep" role="separator"></div>
              {#each [['all', tr('全部帖子')], ['unread', tr('只看未读')]] as [value, label]}
                <button role="menuitemradio" aria-checked={prefs.filter === value} onclick={() => setFilter(value)}>
                  <span class="check">{#if prefs.filter === value}<Check size={15} />{/if}</span>{label}
                </button>
              {/each}
            {/if}
            {#if route.kind === 'forum' && unreadHere > 0}<div class="sep" role="separator"></div><button role="menuitem" onclick={readAll}><CircleCheck size={15} />{tr('全部标为已读')}</button>{/if}
          </div>
        {/if}
      </div>
{/snippet}

{#snippet watchControl()}
    {#if route.kind === 'forum' && session.user && forum}
      <WatchMenu
        label={tr('关注版块')}
        level={watches.forums[route.forumId] ?? 'normal'}
        levels={forumLevels}
        onchange={async (level) => {
          try {
            await watchForum(route.forumId, level)
            toast({ watching: tr('已关注「{0}」', forum.name), normal: tr('已恢复「{0}」的默认通知', forum.name), muted: tr('已静音「{0}」', forum.name) }[level])
          } catch (err) {
            toast(err.message)
          }
        }}
      />
    {/if}
{/snippet}

<section class="column" aria-label={tr('帖子列表')}>
  {#if route.kind === 'forum' && session.user}
    <ForumListHeader forumId={route.forumId} bind:query onsearch={search} oncreate={() => requireLogin(() => openComposer())}>
      {#snippet filters()}{@render sortControl()}{/snippet}
      {#snippet settings()}{@render watchControl()}{/snippet}
    </ForumListHeader>
  {:else}
  <header>
    <button class="icon-btn drawer" onclick={() => (ui.drawer = true)} aria-label={tr('打开版块列表')}><Menu size={19} /></button>
    <form role="search" onsubmit={search}>
      <Search size={15} />
      <input class="input" type="search" enterkeyhint="search" placeholder={tr('搜索帖子')} aria-label={tr('搜索帖子')} maxlength="200" bind:value={query} />
    </form>
    {#if route.kind === 'search'}
      <a class="icon-btn" href={route.forumId ? forumPath(route.forumId) : beforeSearch} aria-label={tr('清除')} title={tr('清除搜索')} onclick={link}><X size={19} /></a>
    {:else if sortable(route.kind)}
      {@render sortControl()}
    {/if}
    {@render watchControl()}
    {#if unreadHere > 0}
      <button class="icon-btn" aria-label={tr('全部标为已读')} title={tr('全部标为已读')} onclick={readAll}><CircleCheck size={19} /></button>
    {/if}
    <button class="icon-btn" aria-label={tr('发帖')} title={tr('发帖')} onclick={() => requireLogin(() => openComposer())}><SquarePen size={19} /></button>
  </header>

  <div class="heading">
    <!-- On a user's page, a forum's or all posts, the title closes the open
         post, back to the profile or home page. -->
    <h1>{#if hasHome}<a href={listHref()} onclick={link}>{title}</a>{:else}{title}{/if}</h1>
    <p>
      {subtitle}{#if route.kind === 'forum' && forum?.moderators?.length}{subtitle ? ' · ' : ''}{tr('版主：')}{#each forum.moderators as m, i (m.id)}{i ? '、' : ''}<a
            class="mod"
            href={userPath(m.username)}
            onclick={link}>{m.display_name}</a
          >{/each}{/if}
    </p>
  </div>

  {/if}

  {#if onlyUnread}
    <div class="active-filters">
      <button type="button" class="filter" title={tr('显示全部帖子')} aria-label={tr('取消只看未读')} onclick={() => setFilter('all')}>
        {tr('只看未读')} <X size={14} />
      </button>
    </div>
  {/if}

  <div class="list" bind:this={scroller} onscroll={listScrolled}>
    {#if needsLogin}
      <div class="state">
        <p>{route.kind === 'following' ? tr('登录后可以查看你关注的人的帖子。') : tr('登录后可以查看收藏的帖子。')}</p>
        <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
      </div>
    {:else if missing}
      <div class="state">
        <p>{route.kind === 'user' ? tr('这个用户不存在。') : tr('这个版块不存在。')}</p>
        <a class="btn" href="/" onclick={link}>{tr('回到首页')}</a>
      </div>
    {:else}
      {#if route.kind === 'forum' || route.kind === 'all'}
        <!-- On a phone, the counts and rules of the home page. -->
        <div class="overview"><ForumView compact /></div>
      {/if}
      {#if route.kind === 'user' && profile.user}
        {@const user = profile.user}
        <!-- Who they are is in the reading pane beside the list, but for on
             a phone. -->
        <div class="profile">
          <Avatar {user} size={44} />
          <div>
            <div class="name">
              {user.display_name}
              {#if user.role !== 'user'}<span class="tag">{user.role === 'admin' ? tr('管理员') : tr('版主')}</span>{/if}
              <span class="tag">{tr('信任 {0} 级', user.trust_level)}</span>
            </div>
            <div class="muted">@{user.username} · {tr('{0} 加入', fullTime(user.created_at).slice(0, 10))}</div>
            {#if user.bio}<p class="bio">{user.bio}</p>{/if}
            {#if badges.length}
              <div class="badges" aria-label={tr('勋章')}>
                {#each badges as badge (badge.id)}
                  <span class="badge {badge.tier}" title="{tierNames[badge.tier]}{tr('牌勋章：')}{badge.description}{badge.reason ? `（${badge.reason}）` : ''}"
                    ><Award size={12} />{badge.name}</span
                  >
                {/each}
              </div>
            {/if}
            {#if session.user?.id !== user.id && profile.summary}
              <div class="profile-actions">
                <button class="btn small" class:primary={!profile.summary.followed} disabled={following} onclick={() => requireLogin(follow)}>
                  {#if profile.summary.followed}<UserCheck size={14} />{tr('已关注')}{:else}<UserPlus size={14} />{tr('关注')}{/if}
                </button>
                {#if session.user}
                  <button class="btn small" onclick={() => openMessage([user.username])}><Mail size={14} />{tr('发私信')}</button>
                {/if}
              </div>
            {/if}
          </div>
        </div>
        <!-- On a phone the reading pane is not there to show the rest. -->
        <div class="overview"><ProfileView compact /></div>

      {/if}
      {#if route.kind === 'user'}
        <div class="tabs"><Tabs label={tr('内容')} bind:value={userTab} items={userTabs.map(([value,label]) => ({value,label}))} /></div>
      {/if}
      {#if route.kind === 'user' && userTab !== 'posts'}
        {#key route.username + userTab}
          <ActivityList
            username={route.username}
            {scroller}
            kind={userTab === 'replies' ? 'reply' : 'all'}
            order={userTab === 'liked' ? 'likes' : 'new'}
          />
        {/key}
      {:else}
        {#if feed.items.length > 0 || hasDraft}
          {#key feed.key}
          <ul data-feed-key={feed.key}>
            {#if hasDraft}
              <li>
                <button class="card draft" class:current={drafting} aria-current={drafting ? 'page' : undefined} onclick={() => openComposer()}>
                  {#if session.user}<Avatar user={session.user} size={40} />{/if}
                  <span class="text">
                    <span class="meta">
                      <span class="author">{session.user?.display_name}</span>
                      <span>{drafting ? tr('正在撰写') : tr('继续草稿')}</span>
                    </span>
                    <span class="words">
                      <span class="title" class:untitled={!(drafting ? composer.title : composer.draft?.title ?? '').trim()}>
                        <span class="tag">{tr('草稿')}</span>{(drafting ? composer.title : composer.draft?.title ?? '').trim() || tr('无标题')}
                      </span>
                      <span class="excerpt">{plainText((drafting ? composer.body : composer.draft?.body ?? '').slice(0, 4096)) || tr('开始撰写正文…')}</span>
                    </span>
                  </span>
                </button>
              </li>
            {/if}
            {#each feed.items as post (post.id)}
              {@const showForum = route.kind !== 'forum' || post.forum_id !== route.forumId}
              <li data-post-id={post.id} animate:flip={{ duration: reducedMotion ? 0 : 180 }} in:fade={{ duration: !reducedMotion && feed.added.includes(post.id) ? 180 : 0 }}>
                <div
                  class="post-card"
                  class:current={route.postId === post.id && !drafting}
                  class:unread={post.viewer?.unread}
                  class:read={post.viewer && !post.viewer.unread}
                >
                  <PostPicture {post} />
                  <span class="text">
                    <span class="meta">
                      <span class="author">
                        <Byline item={post} />
                      </span>
                      {#if post.like_count > 0}
                        <span class="stat" aria-label="{tr('{0} 赞', post.like_count)}" title="{tr('{0} 赞', post.like_count)}"><ThumbsUp size={12} />{post.like_count}</span>
                      {/if}
                      {#if post.comment_count > 0}
                        <span class="stat" aria-label="{tr('{0} 回复', post.comment_count)}" title="{tr('{0} 条回复', post.comment_count)}">
                          <MessageSquare size={12} />{post.comment_count}
                        </span>
                      {/if}
                      <time datetime={post.created_at} title={fullTime(post.created_at)}>
                        {relativeTime(prefs.sort === 'active' && sortable(route.kind) && post.last_activity_at ? post.last_activity_at : post.created_at)}
                      </time>
                    </span>
                    <span class="words">
                      <a class="title post-link" href={postHref(post.id)} aria-current={route.postId === post.id && !drafting ? 'page' : undefined} onclick={link}>
                        {#if route.kind === 'forum' ? post.pinned : route.kind === 'all' && post.pinned_globally}
                          <span class="tag"><Pin size={11} />{tr('置顶')}</span>
                        {/if}
                        {#if post.featured}<span class="tag featured">{tr('精华')}</span>{/if}
                        {#if post.hidden}<span class="tag hidden">{tr('已隐藏')}</span>{/if}
                        {#if post.pending}<span class="tag hidden">{tr('待审核')}</span>{/if}
                        {#if post.closed || post.archived}<span class="tag state">{post.archived ? tr('已归档') : tr('已关闭')}</span>{/if}
                        {composer.open && composer.post?.id === post.id ? composer.title.trim() || post.title : post.title}
                      </a>
                      {#if post.excerpt}<span class="excerpt">{post.excerpt}</span>{/if}
                      {#if showForum || post.tags?.length}
                        <span class="tags">
                          {#if showForum}<a class="forum-source" href={forumPath(post.forum_id)} onclick={link} title="{tr('所属板块：')}{postForumName(post)}">{postForumName(post)}</a>{/if}
                          {#each post.tags ?? [] as name}<a href={tagPath(name)} onclick={link} title="{tr('标签：')}{name}">{name}</a>{/each}
                        </span>
                      {/if}
                    </span>
                  </span>
                </div>
              </li>
            {/each}
          </ul>
          {/key}
        {/if}

        {#if feed.refreshError}
          <div class="refresh-note" role="status">{tr('更新失败，正在显示之前的内容。')}<button class="btn small" onclick={refreshFeed}>{tr('重试更新')}</button></div>
        {/if}
        {#if feed.loading}
          {#if loadingIndicator.visible}
          <div aria-busy="true" aria-label={tr('加载中')}>
            {#each { length: feed.items.length ? 2 : 8 } as _}
              <div class="placeholder">
                <span class="skeleton" style:width="82%" style:height="15px"></span>
                <span class="skeleton" style:width="40%" style:height="12px"></span>
              </div>
            {/each}
          </div>
          {/if}
        {:else if feed.error}
          <div class="state">
            <p>{feed.error.message}</p>
            <button class="btn" onclick={loadMore}>{tr('重试')}</button>
          </div>
        {:else if feed.items.length === 0 && !hasDraft}
          <div class="state">
            {#if route.kind === 'search'}
              <p>{route.q ? tr('没有找到相关的帖子，换个说法试试。') : tr('输入关键词或一句话来搜索。')}</p>
            {:else if onlyUnread}
              <p>{tr('没有未读的帖子了。')}</p>
              <button class="btn" onclick={() => setFilter('all')}>{tr('查看全部帖子')}</button>
            {:else if route.kind === 'bookmarks'}
              <p>{tr('还没有收藏。读帖时点「收藏」，帖子会出现在这里。')}</p>
            {:else if route.kind === 'following'}
              <p>{tr('你关注的人还没有发帖。在用户主页点「关注」，他们的新帖会出现在这里。')}</p>
            {:else if route.kind === 'user'}
              <p>{tr('还没有发过帖子。')}</p>
            {:else}
              <p>{tr('这里还没有帖子。')}</p>
              <button class="btn primary" onclick={() => requireLogin(() => openComposer())}>{tr('发第一帖')}</button>
            {/if}
          </div>
        {:else if !feed.done}
          {#if !feed.refreshing}<div use:nearEnd></div>{/if}
        {:else if feed.items.length > 15}
          <p class="end">{tr('没有更多了')}</p>
        {/if}
      {/if}
    {/if}
  </div>
</section>

<style>
  .refresh-note { padding: 12px; color: var(--muted); font-size: var(--font-size-secondary, 12px); }

  .column {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg);
  }

  /* Every column's first row is 56px high. Boxes start 12px in and text 24px
     in, in line with the list below. */
  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 5px 0 12px;
  }

  .drawer {
    display: none;
    margin-left: -6px;
  }

  form {
    position: relative;
    flex: 1;
    min-width: 0;
    margin-right: 4px;
  }

  form :global(svg) {
    position: absolute;
    top: 8.5px;
    left: 9px;
    color: var(--muted);
    pointer-events: none;
  }

  form .input {
    height: 32px;
    padding: 0 10px 0 30px;
    border-color: transparent;
    background: var(--tint);
    font-size: var(--font-size-input, 12px);
  }

  /* Focused, it turns white with a thin border, so its edge stays sharp
     under the shadow. */
  form .input:focus {
    border-color: var(--border);
    background: var(--surface);
  }

  .sort {
    position: relative;
    flex: none;
  }

  .icon-btn.active {
    background: var(--selected);
    color: var(--text);
  }

  .menu {
    position: absolute;
    z-index: 5;
    top: calc(100% + 4px);
    right: 0;
    min-width: 132px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 8px 24px rgb(0 0 0 / 14%);
  }

  .menu button {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 7px 12px 7px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    cursor: pointer;
    text-align: left;
    white-space: nowrap;
  }

  .menu button:hover {
    background: var(--tint);
  }

  .menu .sep {
    height: 1px;
    margin: 4px 0;
    background: var(--border);
  }

  .active-filters {
    flex: none;
    padding: 0 24px 8px;
  }

  .filter {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    padding: 3px 8px;
    border: 0;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font: inherit;
    font-size: var(--font-size-secondary, 12px);
    line-height: 18px;
    cursor: pointer;
  }

  .filter:hover {
    box-shadow: inset 0 0 0 1px currentColor;
  }

  .menu [aria-checked='true'] {
    font-weight: 600;
  }

  .check {
    display: inline-flex;
    width: 15px;
    color: var(--accent);
  }

  /* Its top is level with the first item of the forum column and the first
     line of the open post. */
  .heading {
    flex: none;
    padding: 4px 24px 12px;
  }

  h1 {
    overflow: hidden;
    font-size: 21px;
    font-weight: 800;
    letter-spacing: -0.01em;
    line-height: 1.15;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  h1 a {
    color: inherit;
    text-decoration: none;
  }

  .heading p .mod {
    color: var(--text);
    text-decoration: none;
  }

  .heading p .mod:hover {
    text-decoration: underline;
  }

  .heading p {
    margin-top: 3px;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .profile {
    display: flex;
    gap: 12px;
    padding: 6px 24px 14px;
    font-size: var(--font-size-secondary, 12px);
  }

  .profile .name {
    font-size: var(--font-size-body, 14px);
    font-weight: 600;
  }

  .profile-actions {
    display: flex;
    gap: 6px;
    margin-top: 8px;
  }

  .profile-actions .btn {
    gap: 4px;
  }

  .profile,
  .overview {
    display: none;
  }

  @media (max-width: 767px) {
    .profile,
    .overview {
      display: block;
    }

    .profile {
      display: flex;
    }
  }

  .badges {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 8px;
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

  .bio {
    margin-top: 6px;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  /* Rows run the full width of the column, with a faint etched line between
     them: one pixel dark, one pixel light under it. */
  li + li {
    border-top: 1px solid var(--row-border);
    box-shadow: inset 0 1px 0 var(--row-highlight);
  }

  button.card { width: 100%; border: 0; background: none; text-align: left; font: inherit; cursor: pointer; }

  /* The avatar in the middle of its row, however many lines beside it. */
  .post-card,
  .card {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 24px 11px;
    color: var(--text);
    text-decoration: none;
  }

  .post-card:hover {
    background: var(--subtle);
  }

  .post-card.current,
  .card.current {
    background: var(--selected);
  }

  .post-card { position:relative; }
  .post-link { color:inherit; text-decoration:none; }
  .post-link::after { content:''; position:absolute; inset:0; }
  .post-link:focus-visible { outline:none; }
  .post-link:focus-visible::after { outline:2px solid var(--accent); outline-offset:-2px; }
  .tags a { position:relative; z-index:1; color:inherit; text-decoration:none; }
  .tags a:hover { text-decoration:underline; }
  .tags a.forum-source { color:var(--accent); }

  .text {
    flex: 1;
    min-width: 0;
  }

  .words {
    display: block;
  }

  /* One line each for the title and the start of the text, so every post
     takes the same room. */
  .title,
  .excerpt {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .title {
    font-size: var(--font-size-body, 14px);
    line-height: 20px;
  }

  /* The leading dot and title weight together identify unread posts. */
  .unread .title {
    font-weight: 600;
  }

  .untitled {
    color: var(--muted);
  }

  .tag {
    display: inline-block;
    margin-right: 4px;
    padding: 0 5px;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 18px;
    vertical-align: 1px;
  }

  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 8px;
    margin-top: 2px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .tabs {
    margin: 0 24px 8px;
  }

  .tag.state {
    background: var(--tint);
    color: var(--muted);
  }

  .tag.hidden {
    background: var(--danger-soft);
    color: var(--danger);
  }

  .tag.featured {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .excerpt {
    margin-top: 2px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    line-height: 18px;
  }

  .meta {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 1px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  /* Quieter than the title, which is what the eye should land on. */
  .meta .author {
    font-size: var(--font-size-label, 12px);
  }

  .author {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .forum-source {
    color: var(--accent);
    min-width: 0;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .stat,
  time {
    flex: none;
  }

  .stat {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }

  .tag :global(svg) {
    margin-right: 2px;
    vertical-align: -1px;
  }

  .placeholder {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 14px 24px 15px;
  }

  .end {
    padding: 16px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    text-align: center;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  /* A phone's header and list a size up. The search box takes 16px, below
     which iOS zooms the page into it. */
  @media (max-width: 767px) {
    .title {
      font-size: var(--font-size-body, 16px);
    }

    .excerpt {
      font-size: var(--font-size-secondary, 14px);
    }

    .meta {
      font-size: var(--font-size-label, 13px);
    }

    .meta .author {
      font-size: var(--font-size-secondary, 14px);
    }

    .tag,
    .tags {
      font-size: var(--font-size-label, 12px);
    }

    h1 {
      font-size: 24px;
    }

    .heading p {
      margin-top: 4px;
      font-size: var(--font-size-body, 14px);
    }

    form .input {
      height: 36px;
      padding-left: 32px;
      font-size: var(--font-size-input, 16px);
    }

    form :global(svg) {
      top: 10.5px;
      left: 10px;
    }
  }
</style>
