<script>
  import { tr } from '../lib/i18n.svelte.js'
  // A button that opens the emoji picker: what was used last, every emoji by
  // kind, and a search by Chinese word or shortcode. onpick receives the
  // emoji's characters; what the picker was opened from keeps its focus,
  // and the cursor stays where it was.
  import Smile from '@lucide/svelte/icons/face-slightly-smiling-plus'
  import Clock from '@lucide/svelte/icons/clock'
  import Face from '@lucide/svelte/icons/face-slightly-smiling'
  import Hand from '@lucide/svelte/icons/hand'
  import Paw from '@lucide/svelte/icons/paw-print'
  import Apple from '@lucide/svelte/icons/apple'
  import Plane from '@lucide/svelte/icons/plane'
  import Ball from '@lucide/svelte/icons/volleyball'
  import Bulb from '@lucide/svelte/icons/lightbulb'
  import Heart from '@lucide/svelte/icons/heart'
  import Flag from '@lucide/svelte/icons/flag'
  import Search from '@lucide/svelte/icons/search'
  import { loadEmoji, recentEmoji, rememberEmoji, search } from '../lib/emoji.js'

  let { onpick, size = 16, class: buttonClass = '', title = tr('插入表情') } = $props()

  const icons = {
    recent: Clock,
    'smileys-emotion': Face,
    'people-body': Hand,
    'animals-nature': Paw,
    'food-drink': Apple,
    'travel-places': Plane,
    activities: Ball,
    objects: Bulb,
    symbols: Heart,
    flags: Flag,
  }
  const columns = 9
  const width = 360
  const height = 400

  let open = $state(false)
  let data = $state(null)
  let query = $state('')
  let recent = $state([])
  let current = $state('smileys-emotion')
  let shown = $state(null)
  let place = $state({ top: 0, left: 0, width })
  let trigger
  let panel = $state()
  let body = $state()
  let searchBox = $state()

  const results = $derived(data && query.trim() ? search(data.all, query, 90) : null)
  const byChar = $derived(data ? new Map(data.all.map((e) => [e.char, e])) : new Map())
  const sections = $derived.by(() => {
    if (!data) return []
    const list = data.groups.map((g) => ({ key: g.key, name: g.name, items: g.items }))
    const used = recent.map((c) => byChar.get(c) ?? { char: c, name: '', codes: [], tags: [] })
    return used.length ? [{ key: 'recent', name: tr('最近使用'), items: used }, ...list] : list
  })

  function placeIt() {
    const rect = trigger.getBoundingClientRect()
    const w = Math.min(width, innerWidth - 16)
    const h = Math.min(height, innerHeight - 16)
    const below = innerHeight - rect.bottom - 8
    const top = below >= h || below >= rect.top - 8 ? Math.min(rect.bottom + 6, innerHeight - h - 8) : Math.max(8, rect.top - h - 6)
    const left = Math.max(8, Math.min(rect.left, innerWidth - w - 8))
    place = { top, left, width: w, height: h }
  }

  async function toggle() {
    if (open) return close()
    recent = recentEmoji()
    query = ''
    shown = null
    placeIt()
    open = true
    data ??= await loadEmoji()
    current = recent.length ? 'recent' : 'smileys-emotion'
    // A phone's keyboard would cover the emoji; there one taps the search box.
    if (matchMedia('(pointer: fine)').matches) setTimeout(() => searchBox?.focus())
  }

  function close() {
    open = false
  }

  function pick(item, event) {
    rememberEmoji(item.char)
    onpick?.(item.char)
    // Shift keeps it open, to put in several.
    if (event?.shiftKey) recent = recentEmoji()
    else close()
  }

  function jump(key) {
    query = ''
    current = key
    requestAnimationFrame(() => {
      const section = body?.querySelector(`[data-section="${key}"]`)
      if (section) body.scrollTop = section.offsetTop - body.offsetTop
    })
  }

  function scrolled() {
    if (results) return
    let at = sections[0]?.key
    for (const section of body.querySelectorAll('[data-section]')) {
      if (section.offsetTop - body.offsetTop <= body.scrollTop + 8) at = section.dataset.section
    }
    current = at
  }

  // The arrows move between the emoji as on a grid.
  function gridKey(event) {
    const buttons = [...body.querySelectorAll('button[data-char]')]
    const i = buttons.indexOf(document.activeElement)
    if (i < 0) return
    const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: columns, ArrowUp: -columns }[event.key]
    if (!step) return
    event.preventDefault()
    const next = i + step
    if (next < 0) return searchBox?.focus()
    buttons[Math.min(next, buttons.length - 1)]?.focus()
  }

  function searchKey(event) {
    if (event.key === 'Enter') {
      event.preventDefault()
      if (results?.[0]) pick(results[0], event)
    } else if (event.key === 'ArrowDown') {
      event.preventDefault()
      body?.querySelector('button[data-char]')?.focus()
    }
  }

  $effect(() => {
    if (!open) return
    const away = (event) => {
      if (!panel?.contains(event.target) && !trigger.contains(event.target)) close()
    }
    const escape = (event) => {
      if (event.key === 'Escape') {
        event.stopPropagation()
        event.preventDefault()
        close()
      }
    }
    const moved = (event) => {
      if (!panel?.contains(event.target)) placeIt()
    }
    document.addEventListener('pointerdown', away, true)
    document.addEventListener('keydown', escape, true)
    addEventListener('resize', placeIt)
    addEventListener('scroll', moved, true)
    return () => {
      document.removeEventListener('pointerdown', away, true)
      document.removeEventListener('keydown', escape, true)
      removeEventListener('resize', placeIt)
      removeEventListener('scroll', moved, true)
    }
  })
</script>

<button
  type="button"
  class={buttonClass}
  class:on={open}
  bind:this={trigger}
  aria-label={title}
  {title}
  aria-haspopup="dialog"
  aria-expanded={open}
  onmousedown={(event) => event.preventDefault()}
  onclick={toggle}
>
  <Smile {size} />
</button>

{#if open}
  <div
    class="picker"
    role="dialog"
    aria-label={tr('选择表情')}
    tabindex="-1"
    bind:this={panel}
    style:top="{place.top}px"
    style:left="{place.left}px"
    style:width="{place.width}px"
    style:height="{place.height}px"
  >
    <div class="find">
      <Search size={15} />
      <input bind:this={searchBox} bind:value={query} onkeydown={searchKey} placeholder={tr('搜索表情，例如 笑、赞、猫、rocket')} aria-label={tr('搜索表情')} autocomplete="off" spellcheck="false" />
    </div>
    {#if data}
      <div class="kinds" role="tablist" aria-label={tr('表情分类')}>
        {#each sections as section (section.key)}
          {@const Icon = icons[section.key]}
          <button
            type="button"
            role="tab"
            aria-selected={!results && current === section.key}
            class:on={!results && current === section.key}
            title={section.name}
            aria-label={section.name}
            onmousedown={(event) => event.preventDefault()}
            onclick={() => jump(section.key)}><Icon size={16} /></button
          >
        {/each}
      </div>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="body" bind:this={body} onscroll={scrolled} onkeydown={gridKey}>
        {#snippet grid(items)}
          <div class="grid">
            {#each items as item (item.char)}
              <button
                type="button"
                data-char={item.char}
                tabindex="-1"
                title={item.name}
                aria-label={item.name || item.char}
                onmousedown={(event) => event.preventDefault()}
                onmouseenter={() => (shown = item)}
                onfocus={() => (shown = item)}
                onclick={(event) => pick(item, event)}>{item.char}</button
              >
            {/each}
          </div>
        {/snippet}
        {#if results}
          {#if results.length}
            <h3>{tr('搜索结果')}</h3>
            {@render grid(results)}
          {:else}
            <p class="none">{tr('没有找到「{0}」相关的表情', query.trim())}</p>
          {/if}
        {:else}
          {#each sections as section (section.key)}
            <section data-section={section.key}>
              <h3>{section.name}</h3>
              {@render grid(section.items)}
            </section>
          {/each}
        {/if}
      </div>
      <div class="foot">
        {#if shown}
          <span class="big">{shown.char}</span>
          <span class="what">
            <strong>{shown.name}</strong>
            {#if shown.codes.length}<code>:{shown.codes[0]}:</code>{/if}
          </span>
        {:else}
          <span class="hint">{tr('按住 Shift 点选可以连续插入；正文里输入 :smile 这样的短代码也行')}</span>
        {/if}
      </div>
    {:else}
      <p class="none">{tr('正在载入表情…')}</p>
    {/if}
  </div>
{/if}

<style>
  .picker {
    position: fixed;
    z-index: 50;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 12px 40px rgb(0 0 0 / 18%);
    animation: pop 0.14s cubic-bezier(0.2, 0.8, 0.2, 1);
  }

  .find {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    margin: 10px 10px 6px;
    padding: 0 10px;
    border-radius: 8px;
    background: var(--tint);
    color: var(--muted);
  }

  .find input {
    flex: 1;
    min-width: 0;
    height: 34px;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font-size: var(--font-size-input, 14px);
  }

  .kinds {
    display: flex;
    flex: none;
    justify-content: space-between;
    padding: 0 8px 4px;
    border-bottom: 1px solid var(--border);
  }

  .kinds button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .kinds button:hover {
    background: var(--tint);
    color: var(--text);
  }

  .kinds button.on {
    background: var(--accent-soft);
    color: var(--accent-strong);
  }

  .body {
    flex: 1;
    min-height: 0;
    padding: 0 8px 8px;
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  section {
    content-visibility: auto;
    contain-intrinsic-size: auto 300px;
  }

  h3 {
    position: sticky;
    z-index: 1;
    top: 0;
    margin: 0;
    padding: 8px 4px 4px;
    background: var(--surface);
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    font-weight: 500;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(9, 1fr);
  }

  .grid button {
    display: flex;
    align-items: center;
    justify-content: center;
    aspect-ratio: 1;
    padding: 0;
    border: 0;
    border-radius: 8px;
    background: none;
    font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', 'Segoe UI Symbol', sans-serif;
    font-size: 24px;
    line-height: 1;
    cursor: pointer;
    transition: transform 0.08s;
  }

  .grid button:hover,
  .grid button:focus-visible {
    background: var(--tint);
    outline: none;
    transform: scale(1.15);
  }

  .none {
    padding: 24px 12px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
    text-align: center;
  }

  .foot {
    display: flex;
    flex: none;
    align-items: center;
    gap: 10px;
    height: 48px;
    padding: 0 12px;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .big {
    font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', sans-serif;
    font-size: 28px;
    line-height: 1;
  }

  .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
    font-size: var(--font-size-secondary, 13px);
  }

  .what strong {
    overflow: hidden;
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .what code {
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .hint {
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
    line-height: 1.4;
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: translateY(4px) scale(0.98);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .picker {
      animation: none;
    }

    .grid button {
      transition: none;
    }
  }
</style>
