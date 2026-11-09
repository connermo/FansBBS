<script>
  import { navigate } from '../lib/router.svelte.js'

  let switching = $state(false), navigation = 0
  async function switchTab(event, page) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    const path = event.currentTarget.getAttribute('href'), mine = ++navigation
    switching = true
    try {
      if (page === 'todos') await import('./TodoPage.svelte')
      else await Promise.all([import('./PostColumn.svelte'), import('./PostPane.svelte')])
      if (mine === navigation) navigate(path)
    } catch { if (mine === navigation) navigate(path) }
    finally { if (mine === navigation) switching = false }
  }

  let { forumId, active = 'posts', count = null, wide = false } = $props()
</script>

<nav class="forum-tabs" class:wide aria-label="板块内容" aria-busy={switching}>
  <a href={`/f/${forumId}`} onclick={(event) => switchTab(event, 'posts')} class:active={active === 'posts'} aria-current={active === 'posts' ? 'page' : undefined}>帖子</a>
  <a href={`/f/${forumId}/todos`} onclick={(event) => switchTab(event, 'todos')} class:active={active === 'todos'} aria-current={active === 'todos' ? 'page' : undefined}>
    待办{#if count !== null && count > 0}<span class="badge">{count}</span>{/if}
  </a>
</nav>

<style>
 .forum-tabs { display:flex; flex-shrink:0; gap:4px; padding:0 24px 12px; }
 .forum-tabs.wide { padding-inline:28px; }
 a { display:inline-flex; align-items:center; justify-content:center; gap:6px; min-width:56px; box-sizing:border-box; padding:4px 12px; border-radius:999px; background:none; color:var(--muted); font-size:var(--font-size-secondary,12px); line-height:22px; text-decoration:none; }
 a:hover { color:var(--text); background:var(--subtle); text-decoration:none; }
 a.active { background:var(--selected); color:var(--text); font-weight:600; }
 a:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
 .badge { font-size:11px; color:var(--muted); font-variant-numeric:tabular-nums; }
</style>
