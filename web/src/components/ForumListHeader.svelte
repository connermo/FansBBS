<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Menu from '@lucide/svelte/icons/menu'
  import Search from '@lucide/svelte/icons/search'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import ForumContentTabs from './ForumContentTabs.svelte'
  import { forums } from '../lib/feed.svelte.js'
  import { link, userPath } from '../lib/router.svelte.js'
  import { ui } from '../lib/ui.svelte.js'

  let { forumId, active = 'posts', query = $bindable(''), onsearch, filters, settings, oncreate, canCreate = true } = $props()
  const forum = $derived(forums.items.find((f) => f.id === forumId))
</script>

<header>
  <button class="icon-btn drawer" onclick={() => ui.drawer = true} aria-label={tr('打开版块列表')}><Menu size={19} /></button>
  <form role="search" onsubmit={(event) => { event.preventDefault(); onsearch?.(event) }}>
    <Search size={15} />
    <input class="input" type="search" enterkeyhint="search" placeholder="{active === 'posts' ? tr('搜索帖子') : tr('搜索待办')}" aria-label="{active === 'posts' ? tr('搜索帖子') : tr('搜索待办')}" maxlength="200" bind:value={query} />
  </form>
  <div class="tool">{#if filters}{@render filters()}{/if}</div>
  <div class="tool">{#if settings}{@render settings()}{/if}</div>
  <div class="tool"><button class="icon-btn" aria-label={active === 'posts' ? tr('发帖') : tr('新建待办')} title={canCreate ? active === 'posts' ? tr('发帖') : tr('新建待办') : tr('仅版主可派发待办')} disabled={!canCreate} onclick={oncreate}><SquarePen size={19} /></button></div>
</header>
<div class="heading">
  <h1><a href={active === 'posts' ? `/f/${forumId}` : `/f/${forumId}/todos`} onclick={link}>{forum?.name || tr('版块')}</a></h1>
  <p title={forum?.description || undefined}>{forum?.description || (forum?.moderators?.length ? '' : tr('版块'))}{#if forum?.moderators?.length}{forum.description ? ' · ' : ''}{tr('版主：')}{#each forum.moderators as m,i (m.id)}{i ? '、' : ''}<a href={userPath(m.username)} onclick={link}>{m.display_name}</a>{/each}{/if}</p>
</div>
<ForumContentTabs {forumId} {active} />

<style>
 header { display:flex; align-items:center; flex:none; gap:2px; height:56px; padding:0 5px 0 12px; }
 .drawer { display:none; margin-left:-6px; }
 form { position:relative; flex:1; min-width:0; margin-right:4px; }
 form :global(svg) { position:absolute; top:8.5px; left:9px; color:var(--muted); pointer-events:none; }
 input { width:100%; height:32px; padding:0 10px 0 30px; border-color:transparent; background:var(--tint); font-size:var(--font-size-input,12px); }
 input:focus { border-color:var(--border); background:var(--surface); }
 .tool { display:flex; align-items:center; justify-content:center; flex:0 0 32px; width:32px; height:32px; }
 .heading { box-sizing:border-box; flex:none; height:68px; padding:4px 24px 12px; overflow:hidden; }
 h1 { overflow:hidden; margin:0; font-size:21px; font-weight:800; letter-spacing:-.01em; line-height:28px; white-space:nowrap; text-overflow:ellipsis; }
 h1 a { color:inherit; text-decoration:none; }
 p { overflow:hidden; margin:3px 0 0; color:var(--muted); font-size:var(--font-size-secondary,12px); line-height:18px; white-space:nowrap; text-overflow:ellipsis; }
 p a { color:var(--text); text-decoration:none; } p a:hover { text-decoration:underline; }
 @media(max-width:1199px) { .drawer { display:inline-flex; } }
 @media(max-width:767px) { .heading { height:74px; } h1 { font-size:24px; line-height:30px; } p { margin-top:4px; font-size:var(--font-size-body,14px); line-height:20px; } input { height:36px; padding-left:32px; font-size:var(--font-size-input,16px); } form :global(svg) { top:10.5px; } }
</style>
