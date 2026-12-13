<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The forums as the forum column lists them, in their groups, put in
  // order by dragging: a forum by its handle within its group or into
  // another, taking its sub-forums along; a sub-forum among its siblings;
  // a group among the groups. The arrow keys on a handle move it a place.
  // Every move is handed to onarrange whole: the groups' ids in order, and
  // every forum in order, each top-level one with its group.
  import GripVertical from '@lucide/svelte/icons/grip-vertical'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import ForumIcon from './ForumIcon.svelte'

  // head names the columns, over the rows; newRow is the form a forum is
  // filled in on in place, given where it goes ({ sub, groupId, parentId }),
  // and onadd is told the same as one is begun.
  let { items, groups, row, head, newRow, onarrange, onadd, oneditgroup, onremovegroup } = $props()

  // Where a forum is being added in place: at the end of a group, or under
  // a parent as a sub-forum.
  let adding = $state(null)

  export function add({ groupId = null, parentId = null } = {}) {
    adding = { groupId, parentId }
    onadd?.(adding)
  }

  export function done() {
    adding = null
  }

  // Each section: a group (null for none) and its top-level forums, each
  // with its sub-forums. A forum in a group that is gone is in none.
  const sections = $derived.by(() => {
    const known = new Set(groups.map((g) => g.id))
    const tops = items.filter((f) => !f.parent_id || !items.some((p) => p.id === f.parent_id))
    const block = (forum) => ({ forum, subs: items.filter((f) => f.parent_id === forum.id) })
    return [null, ...groups].map((group) => ({
      group,
      blocks: tops.filter((f) => (known.has(f.group_id) ? f.group_id : null) === (group?.id ?? null)).map(block),
    }))
  })

  // The order as it is, to change and hand on.
  function order() {
    return { groups: groups.map((g) => g.id), sections: sections.map((s) => ({ group: s.group, blocks: s.blocks.map((b) => ({ forum: b.forum, subs: [...b.subs] })) })) }
  }

  function commit({ groups: groupIds, sections: placed }) {
    const forums = []
    for (const s of placed) {
      for (const b of s.blocks) {
        forums.push({ id: b.forum.id, group_id: s.group?.id ?? null })
        for (const sub of b.subs) forums.push({ id: sub.id, group_id: null })
      }
    }
    onarrange({ groups: groupIds, forums })
  }

  // Where a move puts what is moved: by section (group id or null) and
  // index for a forum, by index for a group, by parent and index for a
  // sub-forum. Indexes count what is left once the moved one is taken out.
  function move(what, to) {
    const next = order()
    if (what.kind === 'group') {
      const ids = next.groups.filter((id) => id !== what.id)
      ids.splice(to.index, 0, what.id)
      if (ids.join() === next.groups.join()) return
      next.groups = ids
      next.sections = [next.sections[0], ...ids.map((id) => next.sections.find((s) => s.group?.id === id))]
    } else if (what.kind === 'forum') {
      const from = next.sections.find((s) => s.blocks.some((b) => b.forum.id === what.id))
      const at = from.blocks.findIndex((b) => b.forum.id === what.id)
      const [taken] = from.blocks.splice(at, 1)
      const into = next.sections.find((s) => (s.group?.id ?? null) === to.section)
      if (into === from && to.index === at) return
      into.blocks.splice(to.index, 0, taken)
    } else {
      const parent = next.sections.flatMap((s) => s.blocks).find((b) => b.forum.id === what.parent)
      const at = parent.subs.findIndex((f) => f.id === what.id)
      if (to.index === at) return
      const [taken] = parent.subs.splice(at, 1)
      parent.subs.splice(to.index, 0, taken)
    }
    commit(next)
  }

  // The arrow keys move a handle's forum or group one place; a forum at the
  // end of its group goes on into the next.
  function key(event, what) {
    const step = { ArrowUp: -1, ArrowDown: 1 }[event.key]
    if (!step) return
    event.preventDefault()
    if (what.kind === 'group') {
      const i = groups.findIndex((g) => g.id === what.id) + step
      if (i >= 0 && i < groups.length) move(what, { index: i })
    } else if (what.kind === 'sub') {
      const subs = items.filter((f) => f.parent_id === what.parent)
      const i = subs.findIndex((f) => f.id === what.id) + step
      if (i >= 0 && i < subs.length) move(what, { index: i })
    } else {
      const s = sections.findIndex((x) => x.blocks.some((b) => b.forum.id === what.id))
      const i = sections[s].blocks.findIndex((b) => b.forum.id === what.id) + step
      if (i >= 0 && i < sections[s].blocks.length) move(what, { section: sections[s].group?.id ?? null, index: i })
      else if (sections[s + step]) move(what, { section: sections[s + step].group?.id ?? null, index: step < 0 ? sections[s + step].blocks.length : 0 })
    }
    // Back on the handle once it has moved.
    const handle = event.currentTarget
    queueMicrotask(() => handle.isConnected && handle.focus())
  }

  // Dragging: what is dragged, where the pointer is, and where it would go.
  let list = $state()
  let dragging = $state(null)
  let target = $state(null)
  let start = null

  function grab(event, what) {
    if (event.button !== 0) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    start = { x: event.clientX, y: event.clientY, what, id: event.pointerId }
  }

  function drag(event) {
    if (!start || event.pointerId !== start.id) return
    if (!dragging) {
      if (Math.abs(event.clientX - start.x) + Math.abs(event.clientY - start.y) < 5) return
      dragging = { ...start.what, x: event.clientX, y: event.clientY }
      scrolling()
    }
    dragging.x = event.clientX
    dragging.y = event.clientY
    aim()
  }

  function drop(event) {
    if (!start || event.pointerId !== start.id) return
    start = null
    const was = dragging
    const to = target
    dragging = target = null
    if (was && to) move(was, to)
  }

  // Where among the elements, the one dragged left out, y falls: the index
  // to put it at, and the element it would go before (null at the end).
  function place(elements, y, id) {
    const rest = elements.filter((el) => Number(el.dataset.id) !== id)
    const index = rest.filter((el) => {
      const r = el.getBoundingClientRect()
      return r.top + r.height / 2 < y
    }).length
    return { index, before: rest[index] ? Number(rest[index].dataset.id) : null }
  }

  function aim() {
    if (!dragging || !list) return
    const { y, kind, id } = dragging
    if (kind === 'group') {
      target = place([...list.querySelectorAll('[data-group-section]')], y, id)
    } else if (kind === 'sub') {
      target = place([...list.querySelectorAll(`[data-sub-of="${dragging.parent}"]`)], y, id)
    } else {
      // The section the pointer is over, or the nearest.
      const all = [...list.querySelectorAll('[data-section]')]
      let best = all[0]
      let distance = Infinity
      for (const el of all) {
        const r = el.getBoundingClientRect()
        const d = y < r.top ? r.top - y : y > r.bottom ? y - r.bottom : 0
        if (d < distance) [best, distance] = [el, d]
      }
      const section = best.dataset.section === '' ? null : Number(best.dataset.section)
      target = { section, ...place([...best.querySelectorAll(':scope > [data-block]')], y, id) }
    }
  }

  // Near the top or the bottom of what scrolls, it scrolls along.
  function scrolling() {
    let el = list?.parentElement
    while (el && !(el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY))) el = el.parentElement
    const scroller = el ?? document.scrollingElement
    const tick = () => {
      if (!dragging) return
      const box = scroller === document.scrollingElement ? { top: 0, bottom: innerHeight } : scroller.getBoundingClientRect()
      const edge = 56
      const by = dragging.y < box.top + edge ? -(box.top + edge - dragging.y) / 4 : dragging.y > box.bottom - edge ? (dragging.y - box.bottom + edge) / 4 : 0
      if (by) {
        scroller.scrollTop += by
        aim()
      }
      requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
  }

  // Whether the line showing where it would go is before the element of
  // that id (null: at the end) among those of a kind, in a section or under
  // a parent.
  const lineAt = (kind, where, before) =>
    dragging?.kind === kind &&
    target?.before === before &&
    (kind === 'forum' ? target.section === where : kind === 'sub' ? dragging.parent === where : true)

  // Forums not in a group are listed first. With groups and none of them,
  // that place shows only while it is wanted: a forum is being added there,
  // or one dragged there to take it out of its group.
  const shown = (section) =>
    !!section.group ||
    section.blocks.length > 0 ||
    groups.length === 0 ||
    (adding && !adding.parentId && adding.groupId === null) ||
    dragging?.kind === 'forum'
  const label = (what) =>
    what.kind === 'group' ? groups.find((g) => g.id === what.id)?.name : items.find((f) => f.id === what.id)?.name
</script>

{#snippet handle(what, name)}
  <button
    class="handle"
    type="button"
    aria-label="{tr('拖动或用方向键调整 {0} 的位置', name)}"
    title={tr('拖动调整位置')}
    onpointerdown={(event) => grab(event, what)}
    onpointermove={drag}
    onpointerup={drop}
    onpointercancel={() => (start = dragging = target = null)}
    onkeydown={(event) => key(event, what)}><GripVertical size={16} /></button
  >
{/snippet}

{#snippet filling(sub)}
  <div class="forum-row adding" class:sub>
    <span class="spacer"></span>
    {@render newRow({ sub, groupId: adding.groupId, parentId: adding.parentId })}
  </div>
{/snippet}

{#snippet line(show)}
  {#if show}<div class="drop-line" aria-hidden="true"></div>{/if}
{/snippet}

<div class="arrange" class:dragging bind:this={list}>
  {#if head}
    <div class="forum-row head" aria-hidden="true">
      <span class="spacer"></span>
      {@render head()}
    </div>
  {/if}
  {#each sections.filter(shown) as section (section.group?.id ?? 0)}
    {@const where = section.group?.id ?? null}
    {#if section.group}{@render line(lineAt('group', null, where))}{/if}
    <section
      class="section"
      class:moving={dragging?.kind === 'group' && dragging.id === where}
      data-section={where ?? ''}
      data-group-section={section.group ? '' : undefined}
      data-id={where ?? undefined}
      aria-label={section.group ? tr('分组「{0}」', section.group.name) : tr('未分组的版块')}
    >
      {#if section.group || groups.length}
        <header class="group">
          {#if section.group}{@render handle({ kind: 'group', id: where }, section.group.name)}{/if}
          <h3>{section.group ? section.group.name : tr('未分组')}</h3>
          <span class="muted count">{section.blocks.length ? tr('{0} 个版块', section.blocks.length) : section.group || dragging?.kind !== 'forum' ? '' : tr('拖到这里即移出分组')}</span>
          <span class="tools">
            <button
              class="icon-btn row"
              type="button"
              aria-label={section.group ? tr('在「{0}」里新建版块', section.group.name) : tr('新建不分组的版块')}
              title={section.group ? tr('在这个分组里新建版块') : tr('新建版块')}
              onclick={() => add({ groupId: where })}><Plus size={16} /></button
            >
            {#if section.group}
              <button class="icon-btn row" type="button" aria-label="{tr('修改分组')} {section.group.name}" title={tr('改名')} onclick={() => oneditgroup(section.group)}><Pencil size={15} /></button>
              <button class="icon-btn row danger" type="button" aria-label="{tr('删除分组')} {section.group.name}" title={tr('删除分组')} onclick={() => onremovegroup(section.group)}
                ><Trash size={15} /></button
              >
            {/if}
          </span>
        </header>
      {/if}
      {#each section.blocks as block (block.forum.id)}
        {@render line(lineAt('forum', where, block.forum.id))}
        <div class="block" class:moving={dragging?.kind === 'forum' && dragging.id === block.forum.id} data-block data-id={block.forum.id}>
          <div class="forum-row">
            {@render handle({ kind: 'forum', id: block.forum.id }, block.forum.name)}
            {@render row(block.forum)}
          </div>
          {#each block.subs as sub (sub.id)}
            {@render line(lineAt('sub', block.forum.id, sub.id))}
            <div class="forum-row sub" class:moving={dragging?.kind === 'sub' && dragging.id === sub.id} data-sub-of={block.forum.id} data-id={sub.id}>
              {@render handle({ kind: 'sub', id: sub.id, parent: block.forum.id }, sub.name)}
              {@render row(sub)}
            </div>
          {/each}
          {@render line(lineAt('sub', block.forum.id, null))}
          {#if adding?.parentId === block.forum.id}{@render filling(true)}{/if}
        </div>
      {/each}
      {#if section.blocks.length}{@render line(lineAt('forum', where, null))}{/if}
      {#if adding && !adding.parentId && adding.groupId === where}
        {@render filling(false)}
      {:else if section.blocks.length === 0}
        <p class="empty" class:hot={dragging?.kind === 'forum' && target?.section === where}>
          {#if dragging?.kind === 'forum'}{tr('放到这里')}{:else}{groups.length ? tr('这个分组还没有版块，可以把版块拖进来，或') : tr('还没有版块，')}{' '}<button
              class="link"
              type="button"
              onclick={() => add({ groupId: where })}>{tr('新建一个')}</button
            >{/if}
        </p>
      {/if}
    </section>
  {/each}
  {@render line(lineAt('group', null, null))}
</div>

{#if dragging}
  <div class="ghost" style:left="{dragging.x + 14}px" style:top="{dragging.y - 14}px" aria-hidden="true">
    {#if dragging.kind !== 'group'}<ForumIcon name={items.find((f) => f.id === dragging.id)?.icon} size={14} />{/if}{label(dragging)}
  </div>
{/if}

<style>
  /* One table: the names of the columns, then each group as a band over
     its forums. */
  .arrange {
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .arrange.dragging {
    cursor: grabbing;
    user-select: none;
  }

  .section ~ .section {
    border-top: 1px solid var(--border);
  }

  .section.moving,
  .block.moving,
  .forum-row.moving {
    opacity: 0.4;
  }

  .group {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    padding: 0 10px 0 6px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-side);
  }

  .group h3 {
    font-size: var(--font-size-secondary, 14px);
    font-weight: 700;
  }

  /* With no handle, level with the names of those that have one. */
  .group h3:first-child {
    margin-left: 36px;
  }

  .group .count {
    font-size: var(--font-size-label, 12px);
  }

  .tools {
    display: flex;
    align-items: center;
    gap: 2px;
    margin-left: auto;
  }

  .forum-row {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 46px;
    padding: 4px 10px 4px 6px;
    border-bottom: 1px solid var(--border);
  }

  .forum-row.sub {
    background: var(--subtle);
  }

  .section > .block:last-of-type > .forum-row:last-child {
    border-bottom: 0;
  }

  .handle {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 32px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--muted);
    cursor: grab;
    touch-action: none;
  }

  .handle:hover {
    background: var(--tint);
    color: var(--text);
  }

  .drop-line {
    height: 3px;
    margin: -2px 8px;
    border-radius: 2px;
    background: var(--accent);
    position: relative;
    z-index: 1;
  }

  .empty {
    margin: 0;
    padding: 12px 16px 12px 40px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  /* Where a dragged forum would land. */
  .dragging .empty {
    margin: 8px;
    padding: 12px;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
    text-align: center;
  }

  .dragging .empty.hot {
    border-color: var(--accent);
    color: var(--text);
  }

  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
  }

  .adding {
    background: var(--tint);
  }

  .spacer {
    flex: none;
    width: 28px;
  }

  /* The names of the columns, in the same places as what is in them. */
  .head {
    min-height: 34px;
    padding: 0 10px 0 6px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .ghost {
    position: fixed;
    z-index: 50;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    border-radius: var(--radius);
    background: var(--text);
    color: #fff;
    font-size: var(--font-size-label, 13px);
    font-weight: 600;
    pointer-events: none;
    box-shadow: 0 6px 20px rgb(0 0 0 / 20%);
  }
</style>
