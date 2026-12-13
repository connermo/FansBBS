<script>
  // A choice from a short list, in place of the browser's own select: the
  // list it opens looks the same everywhere and matches the sort menu.
  import Check from '@lucide/svelte/icons/check'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import { tick } from 'svelte'

  // options are { value, label, icon? }. placeholder is shown when no option has the
  // value. action makes this a menu of one-off actions: choosing one calls
  // onchange and leaves nothing selected. small is the compact form used
  // inside a line of text. icon, an icon component, makes the button that
  // icon alone, as in the actions at the end of a table row.
  let { value = $bindable(), options, label = '', triggerLabel, placeholder = '', disabled = false, title = '', small = false, action = false, icon = null, align = 'start', optionAvatar, onchange } = $props()

  const listId = $props.id()
  let open = $state(false)
  let button = $state()
  let list = $state()
  // Fixed to the window, so that a dialog or a scrolling box does not clip it.
  let place = $state({ top: 0, left: 0, width: 0, up: false })

  const current = $derived(options.find((o) => o.value === value))

  // Places the list against the button, below it or, without room there,
  // above it; lined up with its left edge, or its right one when the list
  // would run past the window.
  function measure() {
    const box = button.getBoundingClientRect()
    const room = window.innerHeight - box.bottom
    const need = Math.min(options.length * 34 + 10, 280)
    const up = room < need && box.top > room
    const wide = list?.offsetWidth ?? 0
    const left = align === 'end' || box.left + wide > window.innerWidth - 8 ? Math.max(8, box.right - wide) : box.left
    place = { left, width: box.width, up, top: up ? window.innerHeight - box.top + 4 : box.bottom + 4 }
    return box
  }

  async function show(last = false) {
    if (disabled || !options.some((option) => !option.disabled)) return
    measure()
    open = true
    await tick()
    // Now that the list has a width.
    measure()
    // Focusing must not scroll the page behind the list.
    const enabled = [...(list?.querySelectorAll('button:not(:disabled)') || [])]
    const first = last ? enabled.at(-1) : list?.querySelector('[aria-selected="true"]:not(:disabled)') ?? enabled[0]
    first?.focus({ preventScroll: true })
    if (first && list.scrollHeight > list.clientHeight) list.scrollTop = first.offsetTop - list.clientHeight / 2
  }

  function close(refocus = false) {
    if (!open) return
    open = false
    if (refocus) button?.focus()
  }

  function choose(option) {
    close(true)
    if (option.disabled || (!action && option.value === value)) return
    if (!action) value = option.value
    onchange?.(option.value)
  }

  function keys(event) {
    if (!open) {
      if (['ArrowDown','ArrowUp'].includes(event.key)) {event.preventDefault(); show(event.key === 'ArrowUp')}
      return
    }
    const items = [...list.querySelectorAll('button:not(:disabled)')]
    const at = items.indexOf(document.activeElement)
    if (event.key === 'Escape') {
      // Not the dialog this may be in.
      event.preventDefault()
      event.stopPropagation()
      close(true)
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      const step = event.key === 'ArrowDown' ? 1 : -1
      items[(at + step + items.length) % items.length]?.focus()
    } else if (event.key === 'Home' || event.key === 'End') {
      event.preventDefault()
      items.at(event.key === 'Home' ? 0 : -1)?.focus()
    } else if (event.key === 'Tab') {
      close()
    }
  }

  function outside(event) {
    if (open && !button.contains(event.target) && !list?.contains(event.target)) close()
  }

  // When what is behind the list scrolls, the list follows its button, and
  // closes once the button is out of sight.
  function scrolled(event) {
    if (!open || list?.contains(event.target)) return
    const box = measure()
    if (box.bottom < 0 || box.top > window.innerHeight) close()
  }
  $effect(() => {
    if (!open) return
    window.addEventListener('pointerdown', outside)
    window.addEventListener('scroll', scrolled, true)
    const resize = () => close()
    window.addEventListener('resize', resize)
    return () => {
      window.removeEventListener('pointerdown', outside)
      window.removeEventListener('scroll', scrolled, true)
      window.removeEventListener('resize', resize)
    }
  })

</script>



<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="select" class:small class:iconic={icon} onkeydown={keys}>
  {#if icon}
    {@const Icon = icon}
    <button
      type="button"
      class="icon-btn row"
      class:on={open}
      bind:this={button}
      aria-haspopup={action ? "menu" : "listbox"}
      aria-controls={open ? listId : undefined}
      aria-expanded={open}
      aria-label={label}
      {disabled}
      title={title || label}
      onclick={() => (open ? close() : show())}
    >
      <Icon size={16} />
    </button>
  {:else}
    <button
      type="button"
      class="trigger"
      class:open
      bind:this={button}
      aria-haspopup={action ? "menu" : "listbox"}
      aria-controls={open ? listId : undefined}
      aria-expanded={open}
      aria-label={label ? `${label}：${triggerLabel ?? current?.label ?? placeholder}` : undefined}
      {disabled}
      {title}
      onclick={() => (open ? close() : show())}
    >
      {#if current && optionAvatar}{@render optionAvatar(current)}{/if}
      <span class="value" class:empty={!current}>{triggerLabel ?? current?.label ?? placeholder}</span>
      <ChevronDown size={small ? 13 : 15} />
    </button>
  {/if}
  {#if open}
    <div
      class="menu"
      id={listId}
      role={action ? "menu" : "listbox"}
      aria-label={label || undefined}
      bind:this={list}
      style:left="{place.left}px"
      style:min-width="{Math.max(place.width, 132)}px"
      style:top={place.up ? 'auto' : place.top + 'px'}
      style:bottom={place.up ? place.top + 'px' : 'auto'}
    >
      {#each options as option (option.value)}
        <button type="button" role={action ? "menuitem" : "option"} disabled={option.disabled} aria-selected={action ? undefined : option.value === value} onclick={() => choose(option)}>
          <span class="check" class:option-icon={option.icon && option.value !== value}>
            {#if option.value === value}<Check size={15} />
            {:else if option.icon}{@const OptionIcon = option.icon}<OptionIcon size={15} aria-hidden="true" />{/if}
          </span>{#if optionAvatar}{@render optionAvatar(option)}{/if}{option.label}
        </button>
      {/each}
    </div>
  {/if}
</span>

<style>
  .select {
    display: inline-block;
    max-width: 100%;
  }

  .select:not(.small, .iconic) {
    width: 100%;
  }

  /* As wide as the field it is in. */
  :global(.field) > .select {
    display: block;
  }

  .trigger {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    height: var(--control-height);
    padding: 0 8px 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    cursor: pointer;
    text-align: left;
  }

  .trigger:hover:not(:disabled) {
    border-color: var(--border-hover);
  }

  .trigger.open {
    border-color: var(--border-hover);
    background: var(--tint);
  }

  .trigger:disabled {
    opacity: 0.55;
    cursor: default;
  }

  .trigger :global(svg) {
    color: var(--muted);
  }

  .value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .value.empty {
    color: var(--muted);
  }

  .small .trigger {
    gap: 3px;
    height: 20px;
    padding: 0 4px 0 6px;
    border: 0;
    border-radius: 5px;
    background: var(--tint);
    font-size: inherit;
    color: var(--text);
    letter-spacing: 0;
  }

  .small .trigger.open,
  .small .trigger:hover:not(:disabled) {
    background: var(--selected);
  }

  .menu {
    position: fixed;
    z-index: 50;
    max-height: 280px;
    padding: 4px;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: var(--shadow-menu);
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    font-weight: 400;
    letter-spacing: 0;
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

  .menu button:disabled { opacity:var(--disabled-opacity); cursor:default; }

  .menu button:hover:not(:disabled),
  .menu button:focus-visible {
    outline: none;
    background: var(--tint);
  }

  .menu [aria-selected='true'] {
    font-weight: 600;
  }

  .check {
    display: inline-flex;
    flex: none;
    width: 15px;
    color: var(--accent);
  }

  .option-icon {
    color: var(--muted);
  }
</style>
