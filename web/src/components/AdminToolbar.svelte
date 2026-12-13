<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The line above an admin table: what the page is, a search box when the
  // records can be searched, filters, and the button that makes a new one,
  // with any lesser buttons (actions) before it.
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'

  let {
    title,
    description = '',
    search = $bindable(null),
    searchLabel = tr('搜索'),
    onsearch = null,
    create = '',
    oncreate = null,
    busy = false,
    actions = null,
    children = null,
  } = $props()
</script>

<div class="head">
  <div class="text">
    <h2>{title}</h2>
    {#if description}<p class="muted">{description}</p>{/if}
  </div>
  {#if actions || (create && oncreate)}
    <div class="acts">
      {#if actions}{@render actions()}{/if}
      {#if create && oncreate}
        <button class="btn primary" disabled={busy} onclick={oncreate}><Plus size={16} />{create}</button>
      {/if}
    </div>
  {/if}
</div>
{#if search !== null || children}
  <div class="bar">
    {#if search !== null}
      <form
        class="search"
        role="search"
        onsubmit={(event) => {
          event.preventDefault()
          onsearch?.()
        }}
      >
        <Search size={15} />
        <input type="search" bind:value={search} placeholder={searchLabel} aria-label={searchLabel} />
      </form>
    {/if}
    {#if children}<div class="filters">{@render children()}</div>{/if}
  </div>
{/if}

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 14px;
  }

  h2 {
    font-size: 17px;
    font-weight: 700;
  }

  .text p {
    max-width: 680px;
    margin-top: 4px;
    font-size: var(--font-size-secondary, 12px);
  }

  .acts {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
  }

  .acts :global(.btn) {
    gap: 4px;
  }

  @media (max-width: 767px) {
    .head { flex-direction: column; gap: 10px; }
    .acts { flex-wrap: wrap; max-width: 100%; }
    .text { overflow-wrap: anywhere; }
  }

  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 12px;
  }

  .search {
    display: flex;
    flex: 0 1 320px;
    align-items: center;
    gap: 6px;
    height: 34px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--muted);
  }

  .search:focus-within {
    box-shadow: var(--focus-shadow);
  }

  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-input, 13px);
  }

  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  /* A drop-down in the bar is as wide as what it shows, not the bar. */
  .bar .filters :global(.select) {
    width: auto;
    min-width: 140px;
  }
</style>
