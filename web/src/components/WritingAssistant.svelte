<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { onMount } from 'svelte'
  import X from '@lucide/svelte/icons/x'
  import Select from './Select.svelte'
  import AgentAvatar from './AgentAvatar.svelte'
  import AgentPane from './AgentPane.svelte'
  import { api } from '../lib/api.js'
  import { session } from '../lib/session.svelte.js'

  let { postAssistant = false, title = tr('写作助手'), hint = tr('每次发送会附上当前标题、正文和标签；回答可追加到正文。'), appendLabel = tr('追加到正文'), draftId = 'standalone', open, onclose, onavailable, chats = {}, onchat, getContext, onappend, disabled = false, availableWidth = 1200, selection = null, onclearselection, onapply, ondraft } = $props()
  let items = $state([])
  let selected = $state(null)
  let visits = $state({ draftId: null, agents: [] })
  const visited = $derived(visits.draftId === draftId ? visits.agents : [])

  const widthKey = 'fansbbs.writing-width'
  const minimum = 320
  const defaultWidth = 380
  function storedWidth() {
    try {
      const value = Number(localStorage.getItem(widthKey))
      return Number.isFinite(value) && value >= minimum ? Math.min(720, value) : defaultWidth
    } catch { return defaultWidth }
  }
  let width = $state(storedWidth())
  let drag = $state(null)
  const maximum = $derived(Math.max(minimum, Math.min(720, availableWidth - 480)))
  const shownWidth = $derived(Math.min(width, maximum))
  function resize(next, save = true) {
    width = Math.round(Math.max(minimum, Math.min(maximum, next)))
    if (save) {
      try { localStorage.setItem(widthKey, String(width)) } catch { /* Session only. */ }
    }
  }
  function startResize(event) {
    if (event.button !== 0) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    drag = { x: event.clientX, width: shownWidth }
  }
  function finishResize() {
    if (!drag) return
    drag = null
    resize(width)
  }
  function resizeKey(event) {
    const next = { ArrowLeft: shownWidth + 16, ArrowRight: shownWidth - 16, Home: minimum, End: maximum }[event.key]
    if (next === undefined) return
    event.preventDefault()
    event.stopPropagation()
    resize(next)
  }
  // Do not load a chat until the author opens the switch; keep it mounted
  // afterward so closing the sidebar does not interrupt an answer.
  $effect(() => {
    if (open && draftId !== null && selected && !visited.includes(selected)) {
      visits = { draftId, agents: [...visited, selected] }
    }
  })

  onMount(() => {
    let active = true
    const owner = session.user?.id
    async function load() {
      try {
        let cursor
        const owned = []
        do {
          const page = await api('GET', '/api/v1/agents', { query: { scope: 'mine', limit: 50, cursor } })
          if (!active || session.user?.id !== owner) return
          owned.push(...page.items.filter((a) => a.owner.id === owner && !a.disabled))
          cursor = page.next_cursor
        } while (cursor)
        items = owned
        selected = owned[0]?.id ?? null
        onavailable?.(owned.length > 0)
      } catch {
        if (active && session.user?.id === owner) onavailable?.(false)
        // The post editor remains usable if agents are unavailable.
      }
    }
    load()
    return () => { active = false }
  })

</script>

{#if items.length}
  <aside data-writing-assistant class:post-assistant={postAssistant} class:closed={!open} class:resizing={!!drag} style:--writing-width="{shownWidth}px" aria-label={title}>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (Resizable pane separator.) -->
    <div class="resizer" role="separator" tabindex="0" aria-label={tr('调整写作助手宽度')} aria-orientation="vertical"
      aria-valuemin={minimum} aria-valuemax={maximum} aria-valuenow={shownWidth} aria-valuetext={tr('{0} 像素', shownWidth)}
      title={tr('拖动调整宽度，双击恢复默认；方向键微调')}
      onpointerdown={startResize} onpointermove={(event) => { if (drag) resize(drag.width + drag.x - event.clientX, false) }}
      onpointerup={finishResize} onpointercancel={finishResize} onlostpointercapture={finishResize}
      onkeydown={resizeKey} ondblclick={() => resize(defaultWidth)}></div>
    <header>
      {#if !postAssistant}<strong>{title}</strong>{/if}
      <Select small label={!postAssistant ? tr('写作 Agent') : tr('帖子 Agent')} value={selected} options={items.map((a) => ({ value: a.id, label: a.name, agent: a }))} onchange={(id) => selected = id}>
        {#snippet optionAvatar(option)}
          {#if postAssistant}<AgentAvatar agent={option.agent} size={20} />{/if}
        {/snippet}
      </Select>
      <button type="button" class="icon-btn" aria-label={tr('收起{0}', title)} title={tr('收起')} onclick={onclose}><X size={18} /></button>
    </header>
    <p class="hint">{hint}</p>
    {#if draftId === null}
      <p class="hint" role="status">{tr('正在加载帖子…')}</p>
    {:else}
      {#each [{ draftId, chats, onchat, getContext, onappend, ondraft }] as draft (draft.draftId)}
        {#each visited as id (id)}
          <div class="chat" class:closed={selected !== id}>
            <AgentPane embeddedAgentId={id} writingDraftId={draft.draftId} initialChatId={draft.chats[id] ?? null} getWritingContext={draft.getContext}
              onWritingChat={(chatId) => draft.onchat?.(id, chatId)} onAppend={draft.onappend} {appendLabel} appendDisabled={disabled}
              writingSelection={selection} onClearWritingSelection={onclearselection} onWritingApply={onapply} onWritingDraft={draft.ondraft} />
          </div>
        {/each}
      {/each}
    {/if}
  </aside>
{/if}

<style>
  aside { position: relative; display: flex; flex-direction: column; flex: 0 0 var(--writing-width); width: var(--writing-width); min-width: 0; min-height: 0; border-left: 1px solid var(--border); background: var(--bg); }
  .resizer { position: absolute; z-index: 5; top: 0; bottom: 0; left: -5px; width: 9px; cursor: col-resize; touch-action: none; outline: none; }
  .resizer::after { content: ''; position: absolute; left: 4px; top: 0; bottom: 0; width: 2px; background: transparent; }
  .resizer:hover::after, .resizer:focus-visible::after, .resizing .resizer::after { background: var(--accent); }
  .resizing { user-select: none; }
  header { display: flex; align-items: center; gap: 8px; min-height: 56px; padding: 0 12px; }
  header strong { white-space: nowrap; font-size: var(--font-size-body, 14px); }
  header :global(.select) { flex: 1; min-width: 0; }
  .post-assistant header :global(.select) { flex: 0 1 auto; }
  .post-assistant header > button { flex: none; margin-inline-start: auto; }
  .post-assistant header :global(.select .trigger) { height: 32px; gap: 8px; padding-inline: 8px; }
  @media (max-width: 767px) {
    .post-assistant header :global(.select .trigger) { height: 38px; }
  }
  .hint { margin: 0; padding: 0 14px 10px; font-size: var(--font-size-secondary, 12px); color: var(--muted); }
  .chat { display: flex; flex: 1; min-height: 0; min-width: 0; }
  .closed { display: none; }
  @container post-reader (max-width: 699px) {
    .resizer { display: none; }
    aside { flex: 1; width: 100%; border-left: 0; }
  }
  @container writing-editor (max-width: 899px) {
    .resizer { display: none; }
    aside { flex: 1; width: 100%; border-left: 0; }
  }
</style>
