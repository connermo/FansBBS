<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The administrators' announcement, across the top of every page while
  // one is set. Closing it keeps it closed until the text changes.
  import Megaphone from '@lucide/svelte/icons/megaphone'
  import X from '@lucide/svelte/icons/x'
  import { site } from '../lib/site.svelte.js'

  const key = 'fansbbs-notice-closed'
  let closed = $state(localStorage.getItem(key) ?? '')
  const shown = $derived(!!site.notice && closed !== site.notice)

  function close() {
    closed = site.notice
    localStorage.setItem(key, site.notice)
  }
</script>

{#if shown}
  <div class="banner" role="status">
    <Megaphone size={16} />
    <span class="text">{site.notice}</span>
    <button class="icon-btn" aria-label={tr('关闭公告')} title={tr('关闭')} onclick={close}><X size={16} /></button>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    flex: none;
    align-items: center;
    gap: 10px;
    min-height: 38px;
    padding: 6px 8px 6px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--accent-soft);
    font-size: var(--font-size-secondary, 13px);
  }

  .banner :global(svg:first-child) {
    flex: none;
    color: var(--accent);
  }

  .text {
    flex: 1;
    white-space: pre-line;
  }
</style>
