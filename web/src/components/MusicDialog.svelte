<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { uploadImage } from '../lib/api.js'
  import { musicTitle, withMusicCover, musicSource } from '../lib/embeds.js'
  import MusicPlayer from './MusicPlayer.svelte'
  import MediaInput from './MediaInput.svelte'
  import Dialog from './Dialog.svelte'

  let { open = $bindable(false), canUpload, onclosed, oninsert } = $props()
  let text = $state('')
  let input = $state()
  let cover = $state('')
  let uploading = $state(false)
  let error = $state('')
  let picker = $state()
  const href = $derived(cover ? withMusicCover(text.trim(), cover) : text.trim())
  let generation = 0

  async function chooseCover(event) {
    const file = event.target.files[0]
    if (!file || uploading || !canUpload) return
    event.target.value = ''
    const current = ++generation
    uploading = true
    error = ''
    try {
      const saved = await uploadImage(file)
      if (current === generation) cover = saved.path
    } catch (err) {
      if (current === generation) error = err.message
    } finally {
      if (current === generation) uploading = false
    }
  }

  const title = $derived(musicTitle(href))

  $effect(() => {
    if (!open) return
    generation++
    cover = ''
    uploading = false
    error = ''
    text = ''
    const timer = setTimeout(() => input?.focus())
    return () => clearTimeout(timer)
  })

  function submit(event) {
    event.preventDefault()
    if (!title || uploading) return
    oninsert(href)
    open = false
  }
</script>

<Dialog bind:open {onclosed} title={tr('插入音乐')}>
  <MediaInput bind:open {canUpload} {oninsert} kind="audio">
    <form onsubmit={submit}>
      <label class="field">
        <span>{tr('音频直链')}</span>
        <input class="input" bind:this={input} bind:value={text} type="url" required
          placeholder="https://example.com/music.mp3" aria-invalid={!!href && !title} aria-describedby="music-hint" />
      </label>
      <p id="music-hint" class:bad={href && !title}>{tr('请输入 HTTPS 音频直链，支持 MP3、M4A、OGG、WAV、FLAC、AAC 和 Opus。')}</p>
      {#if open && title}
        {#key href}<MusicPlayer {href} {title} preview />{/key}
        {#if canUpload}
          <div class="covers">
            <input hidden type="file" bind:this={picker} accept="image/png,image/jpeg,image/webp,image/gif" onchange={chooseCover} />
            <button type="button" class="btn" disabled={uploading} onclick={() => picker.click()}>
              {uploading ? tr('上传中…') : tr('上传封面')}
            </button>
            {#if musicSource(href).cover}
              <button type="button" class="btn" disabled={uploading} onclick={() => {
                cover = ''
                text = musicSource(text.trim()).src
              }}>{tr('恢复自动封面')}</button>
            {/if}
          </div>
          {#if error}<p class="bad" role="alert">{error}</p>{/if}
        {/if}
      {/if}
      <div class="actions">
        <button class="btn" type="button" onclick={() => (open = false)}>{tr('取消')}</button>
        <button class="btn primary" disabled={!title || uploading}>{tr('插入')}</button>
      </div>
    </form>
  </MediaInput>
</Dialog>

<style>
  p {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }
  .bad {
    color: var(--danger);
  }
  .covers { display: flex; gap: 8px; margin-top: 12px; }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
</style>
