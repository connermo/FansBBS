<script>
  import { tr } from '../lib/i18n.svelte.js'
  // A box to pick a person by typing part of their name: matches show below
  // it as one types. Enter or a click picks the one highlighted; with no
  // match shown yet, Enter takes the one match, or the name as typed.
  import { tick, untrack, onDestroy } from 'svelte'
  import Avatar from './Avatar.svelte'
  import { api } from '../lib/api.js'

  // onpick gets { username, display_name, ... }. exclude are usernames not
  // to offer, those already chosen.
  let { onpick, label = tr('用户名'), placeholder = tr('输入用户名或昵称搜索'), exclude = [], clear = true, showSelected = false, value = $bindable('') } = $props()

  let input = $state(), changeButton = $state(), selected = $state(null)
  let matches = $state([])
  let at = $state(0)
  let open = $state(false)
  let place = $state({ top: 0, left: 0, width: 0 })
  let timer
  let asked = 0
  const id = `picker-${Math.random().toString(36).slice(2, 8)}`

  const offered = $derived(matches.filter((u) => !exclude.some((n) => n.toLowerCase() === u.username.toLowerCase())))

  onDestroy(() => { clearTimeout(timer); asked++ })
  $effect(() => {
    if (!showSelected || clear) return
    const q = value.trim().replace(/^@/, '')
    untrack(() => {
      if (selected?.username.toLowerCase() === q.toLowerCase()) return
      selected = null; matches = []; open = false; clearTimeout(timer)
      const mine = ++asked
      if (!q) return
      timer = setTimeout(async () => {
        try {
          const page = await api('GET', '/api/v1/users/search', { query: { q, limit: 8 } })
          if (mine !== asked) return
          const exact = page.items.find((u) => u.username.toLowerCase() === q.toLowerCase())
          if (exact) { selected = exact; value = exact.username; matches = []; open = false }
          else { matches = page.items; at = 0; open = matches.length > 0; await tick(); if (mine === asked) measure() }
        } catch { /* Keep the typed username for server validation. */ }
      }, 180)
    })
  })
  async function clearSelected() {
    clearTimeout(timer); asked++; selected = null; value = ''; matches = []; open = false
    await tick(); input?.focus()
  }

  function measure() {
    if (!input) return
    const box = input.getBoundingClientRect()
    place = { top: box.bottom + 4, left: box.left, width: box.width }
  }

  function typed() {
    if (showSelected && !clear) return
    clearTimeout(timer)
    const mine = ++asked
    const q = value.trim().replace(/^@/, '')
    if (!q) {
      matches = []
      open = false
      return
    }
    // Asked a moment after typing stops; only the latest answer counts.
    timer = setTimeout(async () => {
      try {
        const page = await api('GET', '/api/v1/users/search', { query: { q, limit: 8 } })
        if (mine !== asked) return
        matches = page.items
        at = 0
        measure()
        open = matches.length > 0
      } catch {
        // Typing the whole username still works.
      }
    }, 180)
  }

  async function pick(user) {
    clearTimeout(timer); asked++
    if (showSelected && !clear && user.id) selected = user
    open = false
    matches = []
    onpick?.(user)
    if (clear) value = ''
    else value = user.username
    await tick()
    if (selected) changeButton?.focus(); else input?.focus()
  }

  function keys(event) {
    if (event.key === 'ArrowDown' && offered.length) {
      event.preventDefault()
      open = true
      at = (at + 1) % offered.length
    } else if (event.key === 'ArrowUp' && offered.length) {
      event.preventDefault()
      at = (at - 1 + offered.length) % offered.length
    } else if (event.key === 'Escape' && open) {
      event.preventDefault()
      event.stopPropagation()
      open = false
    } else if (event.key === 'Enter') {
      event.preventDefault()
      if (open && offered[at]) pick(offered[at])
      else if (value.trim()) settle()
    }
  }

  // Enter before the matches came: ask now, and take the one that has the
  // name typed, or the only one there is; failing that, the name as typed.
  async function settle() {
    clearTimeout(timer)
    const q = value.trim().replace(/^@/, '')
    const mine = ++asked
    let found = []
    try {
      found = (await api('GET', '/api/v1/users/search', { query: { q, limit: 8 } })).items
    } catch {
      // The name as typed, then.
    }
    if (mine !== asked) return
    const exact = found.find((u) => u.username.toLowerCase() === q.toLowerCase())
    pick(exact ?? (found.length === 1 ? found[0] : { username: q, display_name: '' }))
  }
</script>

<svelte:window onresize={() => open && measure()} onscroll={() => open && measure()} />

{#if showSelected && selected && !clear}
 <div class="selected-user" aria-label={tr('已选{0}', label)}>
  <Avatar user={selected} size={32} />
  <span class="selected-names"><strong>{selected.display_name || selected.username}</strong><span>@{selected.username}</span></span>
  <button class="change-user" type="button" bind:this={changeButton} aria-label={tr('更换{0}', label)} onclick={clearSelected}>{tr('更换')}</button>
 </div>
{:else}
<input
  class="input"
  bind:this={input}
  bind:value
  {placeholder}
  aria-label={label}
  role="combobox"
  aria-autocomplete="list"
  aria-expanded={open && offered.length > 0}
  aria-controls={id}
  aria-activedescendant={open && offered[at] ? `${id}-${at}` : undefined}
  autocapitalize="none"
  autocomplete="off"
  spellcheck="false"
  oninput={typed}
  onkeydown={keys}
  onblur={() => setTimeout(() => (open = false), 150)}
/>
{/if}
{#if open && offered.length > 0}
  <ul class="matches" id={id} role="listbox" aria-label={tr('匹配的用户')} style:top="{place.top}px" style:left="{place.left}px" style:width="{place.width}px">
    {#each offered as user, i (user.id)}
      <li id="{id}-{i}" role="option" aria-selected={i === at}>
        <button type="button" tabindex="-1" class:on={i === at} onmousedown={(event) => event.preventDefault()} onclick={() => pick(user)}>
          <Avatar {user} size={22} />
          <span class="name">{user.display_name}</span>
          <span class="muted">@{user.username}</span>
        </button>
      </li>
    {/each}
  </ul>
{/if}

<style>
 .selected-user { display:flex; align-items:center; gap:10px; min-height:54px; padding:9px 12px; border:1px solid var(--border); border-radius:var(--radius); background:var(--surface); }
 .selected-names { display:grid; min-width:0; gap:2px; } .selected-names strong { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; font-size:var(--font-size-secondary,13px); font-weight:600; } .selected-names > span { font-size:var(--font-size-caption,11px); color:var(--muted); }
 button.change-user { width:auto; margin-left:auto; flex:none; padding:4px 8px; color:var(--muted); font-size:var(--font-size-secondary,12px); }

  .matches {
    position: fixed;
    z-index: 60;
    max-height: 280px;
    margin: 0;
    padding: 4px;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 8px 24px rgb(0 0 0 / 14%);
    list-style: none;
  }

  button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-secondary, 13px);
    text-align: left;
    cursor: pointer;
  }

  button.on,
  button:hover {
    background: var(--tint);
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .muted {
    flex: none;
    font-size: var(--font-size-caption, 11px);
  }
</style>
