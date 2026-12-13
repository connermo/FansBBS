<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Upload from '@lucide/svelte/icons/upload'
  import { randomId } from '../lib/browser.js'

  let { open = $bindable(false), onchoose, onupload } = $props()
  const sets = $derived([{ value: 'thumbs', label: tr('卡通表情 · Thumbs') }, { value: 'lorelei', label: tr('简笔人像 · Lorelei') }, { value: 'shapes', label: tr('几何图形 · Shapes') }])
  let style = $state('thumbs')
  let batch = $state(randomId())
  let choices = $state([])
  let selected = $state('')
  let loading = $state(false)
  let saving = $state(false)
  let error = $state('')
  let generation = 0

  $effect(() => {
    if (!open) return
    const id = ++generation
    const kind = style, seed = batch
    loading = true
    selected = ''
    error = ''
    import('../lib/avatarsets.js').then(({ avatarChoices }) => {
      if (id === generation) choices = avatarChoices(kind, seed)
    }).catch(() => { if (id === generation) error = tr('头像集加载失败，请重试') })
      .finally(() => { if (id === generation) loading = false })
    return () => { generation++ }
  })

  async function save() {
    if (!selected || saving) return
    saving = true
    error = ''
    try {
      const { avatarFile } = await import('../lib/avatarsets.js')
      await onchoose(await avatarFile(selected))
      open = false
    } catch (err) { error = err.message }
    finally { saving = false }
  }
</script>

<Dialog bind:open title={tr('选择头像')}>
  <div class="toolbar">
    <Select label={tr('头像集')} bind:value={style} options={sets} disabled={saving} />
    <button type="button" class="btn small" disabled={loading || saving} onclick={() => (batch = randomId())}><RefreshCw size={14} />{tr('换一批')}</button>
  </div>
  {#if loading}<p class="muted" role="status">{tr('正在准备头像…')}</p>
  {:else}
    <div class="choices" aria-label={tr('可选头像')}>
      {#each choices as source, i}
        <button type="button" class:selected={selected === source} aria-label="{tr('选择头像')} {i + 1}" aria-pressed={selected === source} disabled={saving} onclick={() => (selected = source)}><img src={source} alt="" width="56" height="56" /></button>
      {/each}
    </div>
  {/if}
  <p class="credit"><a href="https://www.dicebear.com/" target="_blank" rel="noopener noreferrer">{tr('DiceBear 开源头像')}</a> · <a href="https://creativecommons.org/publicdomain/zero/1.0/" target="_blank" rel="noopener noreferrer">CC0</a></p>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  <div class="actions">
    <button type="button" class="btn" disabled={saving} onclick={() => { onupload(); open = false }}><Upload size={15} />{tr('上传图片')}</button>
    <button type="button" class="btn primary" disabled={!selected || loading || saving} onclick={save}>{saving ? tr('保存中…') : tr('使用此头像')}</button>
  </div>
</Dialog>

<style>
  .toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 16px; }
  .toolbar :global(.select) { flex: 1; min-width: 0; }
  .toolbar > button { flex: none; }
  .choices { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 8px; }
  .choices button { padding: 3px; border: 2px solid transparent; border-radius: 50%; background: var(--tint); cursor: pointer; aspect-ratio: 1; }
  .choices button:hover { background: var(--selected); }
  .choices button.selected { border-color: var(--accent); background: var(--selected); }
  .choices img { display: block; width: 100%; height: 100%; border-radius: 50%; }
  .credit { margin: 12px 0 18px; font-size: var(--font-size-secondary, 12px); color: var(--muted); }
  .credit a { color: inherit; }
  .actions { display: flex; justify-content: space-between; gap: 10px; }
</style>
