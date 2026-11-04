<script>
  // How the visitor follows a post or forum: a bell that opens the levels.
  import Bell from '@lucide/svelte/icons/bell'
  import BellOff from '@lucide/svelte/icons/bell-off'
  import BellRing from '@lucide/svelte/icons/bell-ring'
  import Check from '@lucide/svelte/icons/check'

  // levels are [value, label, description]; level is the current one.
  let { level, levels, label, onchange } = $props()

  let open = $state(false)
  const icons = { watching: BellRing, muted: BellOff }
  const Icon = $derived(icons[level] ?? Bell)
  const current = $derived(levels.find(([value]) => value === level)?.[1] ?? '')
</script>

<svelte:window onclick={() => (open = false)} onkeydown={(event) => event.key === 'Escape' && (open = false)} />

<div class="watch">
  <button
    class="icon-btn"
    class:on={level === 'watching'}
    aria-label={label}
    title="{label}：{current}"
    aria-haspopup="menu"
    aria-expanded={open}
    onclick={(event) => {
      event.stopPropagation()
      open = !open
    }}
  >
    <Icon size={19} />
  </button>
  {#if open}
    <div class="menu" role="menu" aria-label={label}>
      {#each levels as [value, name, description]}
        <button
          role="menuitemradio"
          aria-checked={level === value}
          onclick={() => {
            open = false
            if (value !== level) onchange(value)
          }}
        >
          <span class="check">{#if level === value}<Check size={15} />{/if}</span>
          <span><span class="name">{name}</span><span class="desc">{description}</span></span>
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .watch {
    position: relative;
    flex: none;
  }

  .menu {
    position: absolute;
    z-index: 5;
    top: calc(100% + 4px);
    right: 0;
    width: 240px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 8px 24px rgb(0 0 0 / 14%);
  }

  .menu button {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    width: 100%;
    padding: 7px 12px 7px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    cursor: pointer;
    text-align: left;
  }

  .menu button:hover {
    background: var(--tint);
  }

  .check {
    display: inline-flex;
    flex: none;
    width: 15px;
    padding-top: 2px;
    color: var(--accent);
  }

  .name {
    display: block;
  }

  [aria-checked='true'] .name {
    font-weight: 600;
  }

  .desc {
    display: block;
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
    line-height: 1.4;
  }
</style>
