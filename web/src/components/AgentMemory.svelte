<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { onMount, onDestroy } from 'svelte'
  import Brain from '@lucide/svelte/icons/brain'
  import Clock from '@lucide/svelte/icons/clock'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import { api } from '../lib/api.js'
  let { agentId } = $props()
  let memory = $state(null)
  let busy = $state(false)
  let error = $state('')
  let editing = $state('')
  let text = $state('')
  let kind = $state('long')
  let clearing = $state(false)
  let alive = true
  onDestroy(() => { alive = false })
  onMount(load)
  async function load() {
    busy = true; error = ''
    try { const got = await api('GET', `/api/v1/agents/${agentId}/memory`); if (alive) memory = got }
    catch (err) { if (alive) error = err.message }
    finally { if (alive) busy = false }
  }
  async function change(body) {
    busy = true; error = ''
    try {
      const got = await api('PATCH', `/api/v1/agents/${agentId}/memory`, { body: { revision: memory.revision, ...body } })
      if (!alive) return
      memory = got; clearing = false
      if (body.action === 'save' || body.action === 'clear' || body.id === editing) { editing = ''; text = '' }
    } catch (err) { if (alive) error = err.message }
    finally { if (alive) busy = false }
  }
  function edit(item) { editing = item.id; text = item.text; kind = item.kind; document.querySelector('.memory form')?.scrollIntoView?.({ behavior: 'smooth', block: 'nearest' }) }
</script>

<div class="memory">
  <div class="intro"><span class="intro-icon"><Brain size={25} /></span><div><h3>{tr('让每次对话，都更懂你')}</h3><p class="muted">{tr('留住你的偏好与近期进展，下一次从这里继续。')}</p></div><span class="privacy">{tr('仅你可见')}</span></div>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  <div class="controls">
    {#if memory}<button class="btn small" role="switch" aria-checked={memory.enabled} disabled={busy} onclick={() => change({ action: 'toggle', enabled: !memory.enabled })}>{tr('跨对话记忆：')}{memory.enabled ? tr('已开启') : tr('已关闭')}</button>{/if}
    <button class="btn small plain" disabled={busy} onclick={load}>{tr('刷新记忆')}</button>
  </div>
  {#if !memory}
    <p>{busy ? tr('正在读取记忆…') : tr('暂时无法读取记忆，请重试。')}</p>
  {:else}
    {#if !memory.enabled}<p class="muted">{tr('关闭期间不读取、不自动新增记忆；已有内容保留。')}</p>{/if}
    {#each ['long', 'short'] as group}
      <section class="memory-group">
    <div class="group-heading"><span class="group-icon">{#if group === 'long'}<Sparkles size={18} />{:else}<Clock size={18} />{/if}</span><div><h3>{group === 'long' ? tr('长期记忆') : tr('短期记忆')}</h3><p class="muted">{group === 'long' ? tr('稳定的偏好与事实，持续保留') : tr('近期目标与进展，7 天后自动过期')}</p></div><span class="total">{memory.items.filter((item) => item.kind === group).length}</span></div>
      {#each memory.items.filter((item) => item.kind === group) as item (item.id)}
        <article>
          <p class="text">{item.text}</p>
          <div class="controls">
            <small class="muted">{item.manual ? tr('手动保存') : tr('自动整理')}{item.expires_at ? tr('· {0} 到期', new Date(item.expires_at).toLocaleDateString()) : ''}</small>
            <span class="spacer"></span>
            <button class="btn plain small" disabled={busy} onclick={() => edit(item)}>{tr('编辑')}</button>
            <button class="btn plain small" disabled={busy} onclick={() => change({ action: 'delete', id: item.id })}>{tr('删除')}</button>
          </div>
        </article>
      {:else}<p class="muted empty">{group === 'long' ? tr('暂无长期记忆') : tr('暂无短期记忆')}</p>{/each}
    </section>
    {/each}
    <form onsubmit={(e) => { e.preventDefault(); change({ action: 'save', id: editing, kind, text }) }}>
      <h3>{editing ? tr('编辑记忆') : tr('添加记忆')}</h3>
      <label>{tr('类型')} <select bind:value={kind} disabled={busy}><option value="long">{tr('长期记忆')}</option><option value="short">{tr('短期记忆（7 天）')}</option></select></label>
      <label class="field">{tr('记忆内容')}<textarea bind:value={text} maxlength="600" rows="3" required placeholder={tr('例如：我偏好简洁的中文回答。请勿填写密码或密钥。')} disabled={busy}></textarea></label>
      <div class="controls"><small class="muted">{text.length}/600</small><span class="spacer"></span>
        <button class="btn primary small" disabled={busy || !text.trim()}>{tr('保存记忆')}</button>
        {#if editing}<button type="button" class="btn plain small" onclick={() => { editing = ''; text = '' }}>{tr('取消编辑')}</button>{/if}
      </div>
    </form>
    <details><summary>{tr('记忆如何使用？')}</summary><p class="muted">{tr('普通对话结束后自动整理，可能有遗漏，你可以随时纠正。写作助手只参考长期偏好，不保存草稿或选区。删除聊天不会删除已保存的记忆。请勿保存密码或密钥。')}</p></details>
    {#if clearing}
      <p>{tr('清空所有长期和短期记忆？此操作无法撤销。')}</p>
      <div class="controls"><button class="btn danger small" disabled={busy} onclick={() => change({ action: 'clear' })}>{tr('确认清空')}</button><button class="btn plain small" onclick={() => clearing = false}>{tr('取消')}</button></div>
    {:else if memory.items.length}
      <button class="btn plain small clear" disabled={busy} onclick={() => clearing = true}>{tr('清空所有记忆')}</button>
    {/if}
  {/if}
</div>
<style>
  .memory { max-width: 680px; }
  .intro { display:flex; align-items:center; gap:14px; padding:18px; margin-bottom:18px; background:linear-gradient(120deg,var(--agent-soft),var(--surface)); border:1px solid var(--border); border-radius:14px; }
  .intro-icon { display:flex; color:var(--agent); }
  .intro h3 { margin:0 0 5px; font-size:17px; }
  .intro p,.group-heading p { margin:0; }
  .privacy { margin-left:auto; flex:none; font-size: var(--font-size-caption, 11px); color:var(--muted); }
  .memory > .controls { padding:0 0 16px; border-bottom:1px solid var(--border); }
  [role="switch"][aria-checked="true"] { background:var(--agent-soft); color:var(--agent); border-color:transparent; }
  .memory-group { margin-top:24px; }
  .group-heading { display:flex; align-items:center; gap:10px; margin-bottom:12px; }
  .group-heading h3 { margin:0 0 3px; }
  .group-icon { display:flex; padding:9px; border-radius:10px; background:var(--tint); color:var(--agent); }
  .total { margin-left:auto; color:var(--muted); font-size: var(--font-size-secondary, 12px); background:var(--tint); border-radius:20px; padding:3px 9px; }
  .empty { text-align:center; padding:24px; border:1px dashed var(--border); border-radius:12px; }
  form { margin-top:24px; padding:18px; border:1px solid var(--border); border-radius:12px; background:var(--tint); }
  form h3 { margin:0 0 14px; }
  select { padding:7px 10px; border:1px solid var(--border); border-radius:8px; background:var(--surface); color:var(--text); }
  textarea { margin-top:6px; padding:12px; border:1px solid var(--border); border-radius:9px; background:var(--surface); color:var(--text); font:inherit; line-height:1.6; }
  textarea:focus { outline:2px solid var(--agent); outline-offset:2px; }
  details { margin-top:20px; font-size: var(--font-size-secondary, 13px); color:var(--muted); }
  summary { cursor:pointer; }
  @media(max-width:480px) { .intro { padding:14px; } .privacy { display:none; } form { padding:14px; } }

  .muted { font-size: var(--font-size-secondary, 13px); line-height: 1.6; }
  .controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .spacer { flex: 1; }
  h3 { font-size: var(--font-size-body, 15px); margin: 20px 0 10px; }
  article { padding: 10px 12px; margin: 8px 0; border: 1px solid var(--border); border-radius: 8px; }
  .text { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0 0 8px; }
  textarea { width: 100%; box-sizing: border-box; resize: vertical; }
  .field { margin-top: 10px; }
  .clear { margin-top: 24px; color: var(--danger); }
</style>
