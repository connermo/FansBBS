<script>
  // A box to pick a person by typing part of their name: matches show below
  // it as one types. Enter or a click picks the one highlighted; with no
  // match shown yet, Enter takes the one match, or the name as typed.
  import { tick } from 'svelte'
  import Avatar from './Avatar.svelte'
  import { api } from '../lib/api.js'

  // onpick gets { username, display_name, ... }. exclude are usernames not
  // to offer, those already chosen.
  let { onpick, label = '用户名', placeholder = '输入用户名或昵称搜索', exclude = [], clear = true, value = $bindable('') } = $props()

  let input = $state()
  let matches = $state([])
  let at = $state(0)
  let open = $state(false)
  let place = $state({ top: 0, left: 0, width: 0 })
  let timer
  let asked = 0
  const id = `picker-${Math.random().toString(36).slice(2, 8)}`

  const offered = $derived(matches.filter((u) => !exclude.some((n) => n.toLowerCase() === u.username.toLowerCase())))

  function measure() {
    const box = input.getBoundingClientRect()
    place = { top: box.bottom + 4, left: box.left, width: box.width }
  }

  function typed() {
    clearTimeout(timer)
    const q = value.trim().replace(/^@/, '')
    if (!q) {
      matches = []
      open = false
      return
    }
    // Asked a moment after typing stops; only the latest answer counts.
    timer = setTimeout(async () => {
      const mine = ++asked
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
    open = false
    matches = []
    onpick?.(user)
    if (clear) value = ''
    else value = user.username
    await tick()
    input?.focus()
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
{#if open && offered.length > 0}
  <ul class="matches" id={id} role="listbox" aria-label="匹配的用户" style:top="{place.top}px" style:left="{place.left}px" style:width="{place.width}px">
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
