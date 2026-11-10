<script>
  // Native buttons, one tab stop, automatic activation. Supply panelId when
  // panels coexist in the DOM; route navigation should continue to use links.
  let { items, value = $bindable(), label, variant = 'segmented', onchange } = $props()
  let root
  const selected = $derived(items.some((item) => item.value === value && !item.disabled) ? value : items.find((item) => !item.disabled)?.value)
  function activate(item) {
    if (item.disabled || item.value === value) return
    value = item.value
    onchange?.(value)
  }
  function keys(event) {
    if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
    const buttons = [...root.querySelectorAll('button:not(:disabled)')]
    if (!buttons.length) return
    event.preventDefault()
    const index = buttons.indexOf(document.activeElement)
    const rtl = getComputedStyle(root).direction === 'rtl'
    const step = (event.key === 'ArrowRight' ? 1 : -1) * (rtl ? -1 : 1)
    const target = event.key === 'Home' ? buttons[0] : event.key === 'End' ? buttons.at(-1) : buttons[(index + step + buttons.length) % buttons.length]
    target.focus()
    target.click()
  }
</script>
<div class="ui-tabs" class:pills={variant === 'pills'} class:segmented={variant === 'segmented'} role="tablist" tabindex="-1" aria-label={label} bind:this={root} onkeydown={keys}>
  {#each items as item (item.value)}
    <button type="button" role="tab" aria-selected={selected === item.value} aria-controls={item.panelId} id={item.id} tabindex={selected === item.value ? 0 : -1} disabled={item.disabled} title={item.title} onclick={() => activate(item)}>
      {item.label}{#if item.count !== undefined}<span class="ui-tab-count">{item.count}</span>{/if}
    </button>
  {/each}
</div>
<style>
 .ui-tabs { min-width:0; display:flex; align-items:center; gap:var(--space-4); max-width:100%; overflow-x:auto; scrollbar-width:thin; border-bottom:1px solid var(--border); }
 .ui-tabs:not(.pills,.segmented) { width:100%; }
 button { appearance:none; flex:none; display:inline-flex; align-items:center; justify-content:center; gap:var(--space-2); min-height:var(--control-height); padding:8px 0; border:0; border-bottom:2px solid transparent; border-radius:0; background:none; color:var(--muted); font:inherit; font-size:var(--font-size-body,14px); cursor:pointer; white-space:nowrap; }
 button:hover:not(:disabled) { color:var(--text); }
 button[aria-selected='true'] { color:var(--accent); border-bottom-color:var(--accent); font-weight:600; }
 button:disabled { opacity:var(--disabled-opacity); cursor:default; }
 button:focus-visible { outline:2px solid var(--accent); outline-offset:-2px; }
 .ui-tab-count { font-size:var(--font-size-caption,11px); font-variant-numeric:tabular-nums; }
 .pills,.segmented { gap:var(--space-1); border:0; }
 .pills button,.segmented button { min-height:var(--control-height-small); padding:4px 12px; border:0; border-radius:999px; font-size:var(--font-size-secondary,12px); }
 .pills button:hover:not(:disabled),.segmented button:hover:not(:disabled) { background:var(--tint); }
 .pills button[aria-selected='true'],.segmented button[aria-selected='true'] { color:var(--text); background:var(--selected); }
 .segmented { width:max-content; padding:var(--space-1); background:var(--tint); border-radius:var(--radius); }
 .segmented button { border-radius:calc(var(--radius) - 2px); }
 .segmented button[aria-selected='true'] { background:var(--segment-selected); box-shadow:0 1px 3px rgb(0 0 0 / 12%); }
</style>
