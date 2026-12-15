<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Asks for a video's link and shows what it will be before it goes in:
  // which site, which part and where it starts, and the title and cover the
  // server found for it.
  import Play from '@lucide/svelte/icons/play'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import MediaInput from './MediaInput.svelte'
  import Dialog from './Dialog.svelte'
  import { parseVideo, videoSites } from '../lib/embeds.js'
  import { linkPreview, videoFacts, duration } from '../lib/linkcards.js'

  // oninsert receives the link once it is chosen.
  let { open = $bindable(false), canUpload, onclosed, oninsert } = $props()

  let text = $state('')
  let input = $state()
  // What the server found for the link now in the box, or null.
  let found = $state(null)
  let looking = $state(false)

  const href = $derived(text.trim())
  const video = $derived(href ? parseVideo(href) : null)
  const wrong = $derived(!!href && !video && /^https?:\/\/\S+\.\S+/i.test(href))

  $effect(() => {
    if (!open) return
    text = ''
    // After the dialog has put focus on itself.
    setTimeout(() => input?.focus())
  })

  // Asked for once typing stops, and only for the link still in the box.
  $effect(() => {
    found = null
    looking = false
    if (!video) return
    const asked = href
    looking = true
    const timer = setTimeout(async () => {
      const item = await linkPreview(asked)
      if (asked !== href) return
      found = item && (item.kind === 'bilibili' || item.kind === 'youtube') ? item : null
      looking = false
    }, 300)
    return () => clearTimeout(timer)
  })

  function submit(event) {
    event.preventDefault()
    if (!video) return
    oninsert?.(href)
    open = false
  }
</script>

<Dialog bind:open {onclosed} title={tr('插入视频')}>
  <MediaInput bind:open {canUpload} {oninsert} kind="video">
    <form onsubmit={submit}>
      <label class="field">
        <span>{tr('视频链接')}</span>
        <input
          class="input"
          bind:this={input}
          bind:value={text}
          type="url"
          inputmode="url"
          autocomplete="off"
          spellcheck="false"
          placeholder={tr('粘贴 B 站或 YouTube 视频的链接')}
          aria-invalid={wrong}
          aria-describedby="video-hint"
        />
      </label>

      <div class="stage" class:ready={!!video}>
        {#if video}
          {@const site = videoSites[video.site]}
          {#if found?.image_url}<img src={found.image_url} alt="" />{/if}
          <div class="over" class:dressed={!!found?.image_url}>
            <span class="badge {video.site}">{site.name}</span>
            <span class="play"><Play size={22} fill="currentColor" /></span>
            {#if found}
              <strong>{found.title}</strong>
              <small>{videoFacts(found).join(' · ')}</small>
            {:else if looking}
              <span class="shimmer" aria-hidden="true"></span>
              <small>{tr('正在获取标题和封面…')}</small>
            {:else}
              <strong>{site.label}</strong>
              <small>{tr('暂时取不到标题和封面，发布后照样可以播放')}</small>
            {/if}
          </div>
        {:else}
          <div class="sites">
            <div class="site">
              <span class="badge bilibili">{tr('B 站')}</span>
              <code>bilibili.com/video/BV…</code>
            </div>
            <div class="site">
              <span class="badge youtube">YouTube</span>
              <code>youtube.com/watch?v=… · youtu.be/… · Shorts</code>
            </div>
          </div>
        {/if}
      </div>

      <p id="video-hint" class="hint" class:bad={wrong} role={wrong ? 'alert' : undefined}>
        {#if wrong}
          <CircleAlert size={14} /> {tr('这不是 B 站或 YouTube 的视频链接')}
        {:else if video}
          {[
            video.site === 'bilibili' ? video.id : tr('视频 {0}', video.id),
            video.page && video.page > 1 ? tr('第 {0} P', video.page) : '',
            video.start ? tr('从 {0} 开始', duration(video.start)) : '',
          ]
            .filter(Boolean)
            .join(' · ')}
        {:else}
          {tr('帖子里会显示成视频卡片，读者点了播放才会加载视频。')}
        {/if}
      </p>

      <div class="actions end">
        <button class="btn" type="button" onclick={() => (open = false)}>{tr('取消')}</button>
        <button class="btn primary" disabled={!video}>{tr('插入')}</button>
      </div>
    </form>
  </MediaInput>
</Dialog>

<style>
  .actions {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    margin-top: 16px;
  }

  .field {
    margin-bottom: 12px;
  }

  .stage {
    position: relative;
    display: flex;
    overflow: hidden;
    align-items: center;
    justify-content: center;
    border: 1px dashed var(--border);
    border-radius: 10px;
    background: var(--tint);
    transition:
      background 0.2s,
      border-color 0.2s;
  }

  .stage.ready {
    aspect-ratio: 16 / 9;
    border: 1px solid transparent;
    background: linear-gradient(135deg, #27272a, #18181b);
    color: #f4f4f5;
  }

  .stage img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    animation: show 0.3s ease-out;
  }

  .over {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding: 16px;
    box-sizing: border-box;
    text-align: center;
  }

  .over.dressed {
    background: linear-gradient(to bottom, rgb(0 0 0 / 10%), rgb(0 0 0 / 70%));
  }

  .over .badge {
    position: absolute;
    top: 10px;
    left: 10px;
  }

  .play {
    display: inline-flex;
    padding: 12px 11px 12px 13px;
    border-radius: 50%;
    background: rgb(255 255 255 / 16%);
    backdrop-filter: blur(4px);
  }

  .over strong {
    display: -webkit-box;
    overflow: hidden;
    max-width: 90%;
    font-size: var(--font-size-body, 14px);
    line-height: 1.4;
    text-shadow: 0 1px 3px rgb(0 0 0 / 60%);
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
  }

  .over small {
    color: #d4d4d8;
    font-size: var(--font-size-secondary, 12px);
    text-shadow: 0 1px 2px rgb(0 0 0 / 60%);
  }

  .shimmer {
    width: 60%;
    height: 14px;
    border-radius: 4px;
    background: linear-gradient(90deg, rgb(255 255 255 / 8%), rgb(255 255 255 / 22%), rgb(255 255 255 / 8%));
    background-size: 200% 100%;
    animation: sweep 1.2s linear infinite;
  }

  .sites {
    display: flex;
    flex-direction: column;
    gap: 10px;
    width: 100%;
    min-width: 0;
    padding: 16px;
    box-sizing: border-box;
  }

  .site {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }

  .site code {
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .badge {
    flex: none;
    padding: 2px 8px;
    border-radius: 999px;
    color: #fff;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 18px;
  }

  .badge.bilibili {
    background: #fb7299;
  }

  .badge.youtube {
    background: #e62117;
  }

  .hint {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 20px;
    margin: 10px 0 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .hint.bad {
    color: var(--danger);
  }

  @keyframes sweep {
    to {
      background-position: -200% 0;
    }
  }

  @keyframes show {
    from {
      opacity: 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .shimmer,
    .stage img {
      animation: none;
    }
  }
</style>
