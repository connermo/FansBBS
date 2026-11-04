<script>
  // Choosing a forum's icon: a few common ones, every Lucide icon, or a
  // brand from Simple Icons, found by name. The list of them is fetched
  // when the picker first opens.
  import Search from '@lucide/svelte/icons/search'
  import Dialog from './Dialog.svelte'
  import ForumIcon from './ForumIcon.svelte'
  import { commonIcons } from '../lib/forums.js'

  // onpick takes { name, hex }, hex being a brand's own colour.
  let { open = $bindable(false), value = '', onpick } = $props()

  const tabs = [
    ['common', '常用'],
    ['lucide', '通用图标'],
    ['brand', '品牌标志'],
  ]
  let tab = $state('common')
  let query = $state('')
  let index = $state(null)
  let failed = $state(false)
  // Enough to look through; a narrower search finds the rest.
  const shown = 240

  $effect(() => {
    if (open && !index && !failed) {
      fetch('/icons/index.json')
        .then((r) => (r.ok ? r.json() : Promise.reject()))
        .then((got) => (index = got))
        .catch(() => (failed = true))
    }
  })

  const hexOf = (slug) => index?.brand.find((b) => b[0] === slug)?.[2]

  // Each choice is [name, label, words searched, brand colour].
  const common = () => commonIcons.map(([name, label]) => [name, label, name + ' ' + label, name.startsWith('brand:') ? hexOf(name.slice(6)) : ''])
  const lucide = () => index.lucide.map(([name, tags]) => [name, name, name + ' ' + tags, ''])
  const brand = () => index.brand.map(([slug, title, hex, aka]) => ['brand:' + slug, title, slug + ' ' + title + ' ' + aka, hex])
  const words = $derived(query.trim().toLowerCase().split(/\s+/).filter(Boolean))
  // A search looks through every icon; the tabs are for looking around.
  const searching = $derived(words.length > 0)
  const choices = $derived.by(() => {
    if (!index) return tab === 'common' && !searching ? common() : []
    if (searching) {
      const seen = new Set()
      return [...common(), ...lucide(), ...brand()].filter((c) => !seen.has(c[0]) && seen.add(c[0]))
    }
    return tab === 'common' ? common() : tab === 'lucide' ? lucide() : brand()
  })
  const matches = $derived.by(() => {
    const found = words.length ? choices.filter((c) => words.every((w) => c[2].toLowerCase().includes(w))) : choices
    // Names that start with the search come first.
    if (words.length) found.sort((a, b) => Number(!a[1].toLowerCase().startsWith(words[0])) - Number(!b[1].toLowerCase().startsWith(words[0])))
    return found
  })

  function pick(choice) {
    onpick({ name: choice[0], hex: choice[3] ? '#' + choice[3].toLowerCase() : '' })
    open = false
  }
</script>

<Dialog bind:open title="选择图标" wide>
  <label class="search">
    <Search size={15} />
    <input type="search" bind:value={query} placeholder="搜索全部图标（英文名），如 terminal、cpu、ubuntu、nvidia" aria-label="搜索图标" />
  </label>
  <!-- Picking a tab ends a search, so that what it holds is shown. -->
  <div class="tabs" role="tablist">
    {#each tabs as [key, label] (key)}
      <button role="tab" aria-selected={!searching && tab === key} class:on={!searching && tab === key} onclick={() => ((tab = key), (query = ''))}>{label}</button>
    {/each}
  </div>
  {#if (searching || tab !== 'common') && !index}
    <p class="muted">{failed ? '图标列表加载失败，请刷新后再试。' : '加载中…'}</p>
  {:else if matches.length === 0}
    <p class="muted">没有找到，换个英文词试试。</p>
  {:else}
    <ul class="grid">
      {#each matches.slice(0, shown) as choice (choice[0])}
        <li>
          <button class:current={choice[0] === value} title={choice[1]} onclick={() => pick(choice)}>
            <span class="glyph" style:color={choice[3] ? '#' + choice[3] : null}><ForumIcon name={choice[0]} size={22} /></span>
            <span class="name">{choice[1]}</span>
          </button>
        </li>
      {/each}
    </ul>
    {#if matches.length > shown}<p class="muted more">还有 {matches.length - shown} 个，搜索可以缩小范围。</p>{/if}
  {/if}
  {#if searching ? matches.slice(0, shown).some((c) => c[3]) : tab === 'brand'}
    <p class="muted note">品牌标志来自 Simple Icons，商标归各自所有者；用来指代对应的版块一般没问题，个别品牌对颜色和变形有要求。</p>
  {/if}
</Dialog>

<style>
  .tabs {
    display: flex;
    gap: 4px;
    margin-bottom: 12px;
  }

  .tabs button {
    padding: 5px 12px;
    border: 0;
    border-radius: var(--radius);
    background: none;
    color: var(--muted);
    font: inherit;
    cursor: pointer;
  }

  .tabs button.on {
    background: var(--selected);
    color: var(--text);
    font-weight: 600;
  }

  .search {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--muted);
  }

  .search input {
    flex: 1;
    min-width: 0;
    height: 34px;
    border: 0;
    outline: 0;
    background: none;
    font: inherit;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
    gap: 4px;
    max-height: 52vh;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }

  .grid button {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 10px 4px 8px;
    border: 1px solid transparent;
    border-radius: var(--radius);
    background: none;
    color: var(--text);
    font: inherit;
    cursor: pointer;
  }

  .grid button:hover {
    background: var(--tint);
  }

  .grid button.current {
    border-color: var(--accent);
    background: var(--accent-soft);
  }

  .glyph {
    display: inline-flex;
    color: var(--text);
  }

  .name {
    max-width: 100%;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-body, 11px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .more,
  .note {
    margin-top: 10px;
    font-size: var(--font-size-secondary, 12px);
  }
</style>
