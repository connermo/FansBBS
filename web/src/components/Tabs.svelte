<script>
  // Native buttons, one tab stop, automatic activation. Supply panelId when
  // panels coexist in the DOM; route navigation should continue to use links.
  let { items, value = $bindable(), label, onchange } = $props()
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
<div class="ui-tabs tab-strip" role="tablist" tabindex="-1" aria-label={label} bind:this={root} onkeydown={keys}>
  {#each items as item (item.value)}
    <button class="tab-item" type="button" role="tab" aria-selected={selected === item.value} aria-controls={item.panelId} id={item.id} tabindex={selected === item.value ? 0 : -1} disabled={item.disabled} title={item.title} onclick={() => activate(item)}>
      {item.label}{#if item.count !== undefined}<span class="ui-tab-count">{item.count}</span>{/if}
    </button>
  {/each}
</div>
