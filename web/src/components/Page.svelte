<script>
  import { tr } from '../lib/i18n.svelte.js'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Menu from '@lucide/svelte/icons/menu'
  // A full-width page beside the forum list: settings and administration.
  import { link } from '../lib/router.svelte.js'
  import { ui } from '../lib/ui.svelte.js'

  // wide gives the content the whole width, for tables.
  let { title, wide = false, children } = $props()
</script>

<section class="page" aria-label={title}>
  <header>
    <button class="btn plain small drawer" onclick={() => (ui.drawer = true)} aria-label={tr('打开版块列表')}><Menu size={18} /></button>
    <h1>{title}</h1>
    <a class="btn small" href="/" onclick={link}><ArrowLeft size={15} />{tr('返回论坛')}</a>
  </header>
  <div class="scroll">
    <div class="inner" class:wide>{@render children()}</div>
  </div>
</section>

<style>
  .page {
    display: flex;
    grid-column: span 2;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--surface);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 20px;
    border-bottom: 1px solid var(--border);
  }

  h1 {
    flex: 1;
    font-size: var(--font-size-body, 15px);
  }

  .drawer {
    display: none;
    margin-left: -8px;
    font-size: var(--font-size-body, 15px);
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .inner {
    max-width: 760px;
    margin: 0 auto;
    padding: 20px 32px 48px;
  }

  .inner.wide {
    max-width: none;
    height: 100%;
    padding: 0;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  @media (max-width: 767px) {
    .page {
      grid-column: auto;
    }

    .inner {
      padding: 16px 16px 40px;
    }
  }
</style>
