<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { formats, mediaLimit, uploadMedia, validateMedia } from '../lib/mediaUpload.js'
  import Tabs from './Tabs.svelte'
  import Upload from '@lucide/svelte/icons/upload'

  let { kind, canUpload, busy = false, open = $bindable(), oninsert, children } = $props()
  let mode = $state('link')
  let picker = $state()
  let file = $state(null)
  let error = $state('')
  let controller = $state(null)
  let progress = $state(0)
  const allowed = $derived(canUpload && mediaLimit(kind) > 0)
  const items = $derived([
    { value: 'link', label: tr('外部链接'), disabled: busy || !!controller },
    { value: 'file', label: tr('本地上传'), disabled: busy || !!controller },
  ])

  $effect(() => {
    if (!open) return
    mode = 'link'
    file = null
    error = ''
    return cancel
  })

  function cancel() {
    controller?.abort()
    controller = null
  }

  function select(next) {
    if (!next || controller) return
    error = validateMedia(next, kind)
    file = error ? null : next
  }

  async function insert() {
    if (!file || controller || !allowed) return
    const current = new AbortController()
    controller = current
    progress = 0
    error = ''
    try {
      const { href, label } = await uploadMedia(file, { signal: current.signal, progress: (n) => (progress = n) })
      if (open && !current.signal.aborted) {
        oninsert(href, label)
        open = false
      }
    } catch (err) {
      if (!current.signal.aborted) error = err.status === 415 ? tr('请选择有效的音视频文件') : err.message
    } finally {
      if (controller === current) controller = null
    }
  }
</script>

{#if allowed}
  <div class="modes"><Tabs {items} bind:value={mode} label={tr('插入方式')} /></div>
{/if}
{#if mode === 'link' || !allowed}
  {@render children()}
{:else}
  <input type="file" hidden bind:this={picker} accept={formats[kind]} onchange={(event) => {
    select(event.currentTarget.files[0])
    event.currentTarget.value = ''
  }} />
  <button class="drop" type="button" disabled={!!controller} onclick={() => picker.click()}
    ondragover={(event) => event.preventDefault()} ondrop={(event) => {
      event.preventDefault()
      event.stopPropagation()
      select(event.dataTransfer.files[0])
    }}>
    <Upload size={22} />
    <strong>{file?.name ?? tr('选择文件或拖放到这里')}</strong>
    <span>{formats[kind].replaceAll('.', '').replaceAll(',', ' · ').toUpperCase()}</span>
    <span>{tr('最大 {0} MB', Math.floor(mediaLimit(kind) / (1 << 20)))}</span>
  </button>
  {#if controller}
    <div class="progress" role="status"><progress max="100" value={progress}></progress>{progress}%</div>
  {/if}
  {#if error}<p role="alert">{error}</p>{/if}
  <div class="actions">
    <button class="btn" type="button" onclick={() => controller ? cancel() : (open = false)}>
      {controller ? tr('取消上传') : tr('取消')}
    </button>
    <button class="btn primary" type="button" disabled={!file || !!controller} onclick={insert}>
      {controller ? tr('上传中…') : tr('上传并插入')}
    </button>
  </div>
{/if}

<style>
  .modes { margin-bottom: 16px; }
  .drop {
    display: grid;
    justify-items: center;
    gap: 8px;
    width: 100%;
    padding: 24px 12px;
    border: 1px dashed var(--accent);
    border-radius: 12px;
    background: var(--accent-soft);
    color: var(--accent);
    cursor: pointer;
  }
  .drop strong { max-width: 100%; overflow-wrap: anywhere; }
  .drop span { color: var(--muted); font-size: 12px; }
  .actions, .progress { display: flex; align-items: center; gap: 8px; margin-top: 16px; justify-content: end; }
  progress { flex: 1; min-width: 0; accent-color: var(--accent); }
  p { color: var(--danger); }
</style>
