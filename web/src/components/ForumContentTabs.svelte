<script>
  import { tr } from '../lib/i18n.svelte.js'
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

<nav class="forum-tabs tab-strip" class:wide aria-label={tr('板块内容')} aria-busy={switching}>
  <a class="tab-item" href={`/f/${forumId}`} onclick={(event) => switchTab(event, 'posts')} class:active={active === 'posts'} aria-current={active === 'posts' ? 'page' : undefined}>{tr('帖子')}</a>
  <a class="tab-item" href={`/f/${forumId}/todos`} onclick={(event) => switchTab(event, 'todos')} class:active={active === 'todos'} aria-current={active === 'todos' ? 'page' : undefined}>
    {tr('待办')}{#if count !== null && count > 0}<span class="badge">{count}</span>{/if}
  </a>
</nav>

<style>
 .forum-tabs { flex-shrink:0; width:auto; margin:0 24px 12px; }
 .forum-tabs.wide { margin-inline:28px; }
 a { text-decoration:none; }
 a:hover { text-decoration:none; }
 .badge { font-size:var(--font-size-caption,11px); color:var(--muted); font-variant-numeric:tabular-nums; }
</style>
