<script>
  import Play from '@lucide/svelte/icons/play'
  import Pause from '@lucide/svelte/icons/pause'
  import Volume from '@lucide/svelte/icons/volume-2'
  import Muted from '@lucide/svelte/icons/volume-x'
  import { tr } from '../lib/i18n.svelte.js'
  import { createDSD } from '../lib/dsd.js'
  import { musicMetadata, musicDetails } from '../lib/musicMetadata.js'
  import { musicSource, localMedia } from '../lib/embeds.js'
  import { duration } from '../lib/linkcards.js'

  let { href, title, preview = false } = $props()
  let audio = $state()
  let paused = $state(true)
  let level = $state(0.7)
  let muted = $state(false)
  let position = $state(0)
  let length = $state(NaN)
  let failed = $state(false)
  const total = $derived(Number.isFinite(length) ? length : 0)
  const source = $derived(musicSource(href))
  let metadata = $state(null)
  let brokenCovers = $state([])
  const artwork = $derived([source.cover, metadata?.image_url].find((url) => url && !brokenCovers.includes(url)))
  const credit = $derived([metadata?.details?.artist, metadata?.details?.album].filter(Boolean).join(' · '))
  $effect(() => {
    const url = source.src
    let active = true
    metadata = null
    const timer = setTimeout(async () => {
      const item = await musicMetadata(url)
      if (active) metadata = item
    }, preview ? 300 : 0)
    return () => {
      active = false
      clearTimeout(timer)
      releaseDSD()
    }
  })
  const name = $derived(metadata?.title || title.slice(0, title.lastIndexOf('.')).replaceAll('_', ' ') || title)
  const format = $derived(title.split('.').pop().toUpperCase())
  const host = $derived(localMedia(href) ? tr('本站上传') : new URL(href).hostname)

  const isDSD = $derived(format === 'DSF' || format === 'DFF')
  let player

  function releaseDSD() {
    player?.stop()
    player = null
  }

  async function playDSD() {
    paused = false
    failed = false
    const finish = (error) => {
      if (player !== current) return
      releaseDSD()
      paused = true
      failed = error
      if (!error) position = 0
    }
    let current
    try {
      current = createDSD(source.src, format, (time, seconds) => {
        if (player !== current) return
        position = Math.max(0, time)
        if (seconds > 0) length = seconds
      }, finish)
      player = current
      await current.start(position, muted ? 0 : level)
    } catch {
      finish(true)
    }
  }

  function setVolume(percent) {
    muted = percent === 0
    if (!muted) level = percent / 100
    player?.setVolume(percent / 100)
  }

  function seek(event) {
    position = event.currentTarget.valueAsNumber
    if (isDSD) {
      releaseDSD()
      if (!paused) playDSD()
    }
  }

  async function toggle() {
    if (isDSD) {
      if (!player) return playDSD()
      paused = !paused
      return player.pause(paused)
    }
    if (!paused) return audio.pause()
    if (failed) audio.load()
    failed = false
    try {
      await audio.play()
    } catch (error) {
      if (error.name !== 'AbortError') failed = true
    }
  }
</script>

<div class="player">
  {#if !isDSD}
    <audio bind:this={audio} src={source.src} preload="none" volume={level} bind:muted bind:paused bind:duration={length}
    bind:currentTime={position} onerror={() => (failed = true)}></audio>
  {/if}
  <div class="layout">
    <div class="cover" aria-hidden="true">
      <div class="vinyl" class:playing={!paused}></div>
      <div class="sleeve">
        {#if artwork}
          <img src={artwork} alt="" onerror={(event) => brokenCovers.push(event.currentTarget.getAttribute('src'))} />
        {:else}
          <svg viewBox="0 0 80 80" focusable="false" fill="currentColor">
            <rect width="80" height="80" fill="white" />
            <rect width="80" height="80" opacity=".26" />
            <circle cx="54" cy="26" r="16" fill="white" opacity=".25" />
            <circle cx="54" cy="26" r="11" fill="white" />
            <path d="M0 35 13 27 24 33 32 30 48 39 65 31 80 36V52H0Z" opacity=".36" />
            <path d="M0 32Q13 35 26 43T50 46Q61 41 80 30V52H0Z" opacity=".65" />
            <path d="M0 41Q18 43 35 52H0ZM80 38Q61 44 55 52H80Z" />
            <path d="M0 52H80V80H0Z" opacity=".32" />
            <path d="M44 55H63M49 59H58M45 63H55M49 67H52" stroke="white" stroke-width="1.5" stroke-linecap="round" opacity=".8" />
            <path d="M0 54Q27 57 38 68Q59 68 80 56V80H0Z" />
            <path d="M0 62Q19 67 35 76Q58 74 80 62V80H0Z" fill="black" opacity=".27" />
            <path d="M13 18Q17 18 19 21Q20 17 24 16M26 12Q29 12 30 14Q31 11 34 11" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
          </svg>
        {/if}
      </div>
    </div>
    <div class="details">
      <div class="track">
        <div class="info">
          <strong title={name}>{name}</strong>
          <div class="source">
            <b>{format}</b>
            {#if failed}
              <span role="alert">{tr('无法播放，请检查音频链接')}</span>
            {:else}
              <span title={[credit || host, ...musicDetails(metadata?.details)].join(' · ')}>{credit || host}</span>
            {/if}
          </div>
        </div>
        <div class="volume">
          <button type="button" class="sound" aria-label={muted ? tr('取消静音|audio') : tr('静音|audio')}
            onclick={() => setVolume(muted ? Math.round(level * 100) : 0)}>
            {#if muted}<Muted size={17} />{:else}<Volume size={17} />{/if}
          </button>
          <input type="range" aria-label={tr('音量')} min="0" max="100" value={muted ? 0 : Math.round(level * 100)}
            oninput={(event) => setVolume(event.currentTarget.valueAsNumber)} />
        </div>
        <button type="button" class="play" aria-label={paused ? tr('播放 {0}', name) : tr('暂停播放')} onclick={toggle}>
          {#if paused}<Play size={17} fill="currentColor" />{:else}<Pause size={16} fill="currentColor" />{/if}
        </button>
      </div>
      <div class="timeline">
        {duration(Math.floor(position))}
        <input type="range" aria-label={tr('播放进度')} min="0" max={total} step="0.1" disabled={!total}
          value={position} oninput={isDSD ? undefined : seek} onchange={isDSD ? seek : undefined} />
        <span class="total">{total ? duration(total) : '--:--'}</span>
      </div>
    </div>
  </div>
</div>

<style>
  .player {
    container-type: inline-size;
    --player-ink: var(--ink, var(--accent-fill));
    line-height: 1.3;
    font-family: var(--font, inherit);
  }
  :global(:root[data-theme="dark"]) .player {
    --accent-soft: color-mix(in srgb, var(--accent) 13%, var(--surface));
  }
  .layout {
    display: flex;
    align-items: center;
    gap: 20px;
    padding: 16px 20px 16px 16px;
    border: 1px solid color-mix(in srgb, var(--accent) 14%, var(--border));
    border-radius: 18px;
    background: linear-gradient(110deg, var(--accent-soft), var(--surface) 78%);
  }
  .cover {
    position: relative;
    flex: none;
    width: 104px;
    height: 80px;
  }
  .vinyl, .sleeve {
    position: absolute;
    height: 100%;
    aspect-ratio: 1;
    box-shadow: 0 3px 7px color-mix(in srgb, var(--player-ink) 24%, transparent);
  }
  .vinyl {
    right: 0;
    border-radius: 50%;
    background:
      radial-gradient(circle, #16181c 4%, var(--accent) 5% 27%, transparent 28%),
      repeating-radial-gradient(circle, transparent 0 2px, #ffffff20 2.5px, transparent 3px),
      conic-gradient(#111318, #46484a 15%, #141619 26% 54%, #414244 68%, #111318 82%);
    animation: spin 6s linear infinite paused;
  }
  .playing { animation-play-state: running; }
  @keyframes spin { to { transform: rotate(1turn); } }
  @media (prefers-reduced-motion: reduce) { .vinyl { animation: none; } }
  .sleeve {
    border-radius: 9px;
    overflow: hidden;
    color: var(--player-ink);
  }
  .sleeve:has(svg) {
    box-shadow: 0 2px 3px rgb(0 0 0 / 20%);
  }
  .sleeve:has(svg)::after {
    content: '';
    position: absolute;
    inset: 0;
    border: 1px solid color-mix(in srgb, var(--accent) 38%, transparent);
    border-radius: inherit;
    pointer-events: none;
  }
  /* Composite the artwork before the sleeve clips it so the white sky
     cannot bleed through the mountains at the rounded corners. */
  .sleeve svg {
    display: block;
    width: 100%;
    height: 100%;
    transform: translateZ(0);
  }
  .sleeve img {
    display: block;
    width: 100%;
    height: 100%;
    margin: 0;
    border: none;
    border-radius: inherit;
    object-fit: cover;
  }
  .details { --play-size: 40px; }
  .details, .info { flex: 1; min-width: 0; }
  .track, .source, .timeline { display: flex; align-items: center; gap: 8px; }
  .info strong, .source span {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .info strong {
    color: var(--text);
    font-size: 16px;
    font-weight: 650;
    text-decoration: none;
  }
  .source, .timeline { color: var(--muted); font-size: 12px; }
  .source { margin-top: 5px; }
  .source b {
    font-size: 10px;
    letter-spacing: .05em;
    color: var(--accent);
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    border-radius: 4px;
    padding: 2px 5px;
  }
  [role="alert"] { color: var(--danger); }
  button {
    flex: none;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    cursor: pointer;
    padding: 0;
    border: none;
    border-radius: 50%;
    color: var(--muted);
    background: transparent;
  }
  .volume { display: flex; align-items: center; width: 112px; }
  .sound:hover { background: var(--tint); }
  .play {
    width: var(--play-size);
    height: var(--play-size);
    color: white;
    background: var(--player-ink);
    box-shadow: 0 3px 8px color-mix(in srgb, var(--player-ink) 24%, transparent);
  }
  .play:hover { background: var(--accent-fill-hover); }
  .timeline { margin-top: 9px; font-variant-numeric: tabular-nums; font-size: 11px; }
  .total { flex: 0 0 var(--play-size); text-align: center; white-space: nowrap; }
  input {
    flex: 1;
    min-width: 0;
    width: 0;
    accent-color: var(--accent);
    height: 20px;
    cursor: pointer;
    margin: 0;
  }
  input:disabled { cursor: default; }
  @container (max-width: 440px) {
    :global(:root[data-theme="dark"]) .player {
    --accent-soft: color-mix(in srgb, var(--accent) 13%, var(--surface));
  }
  .layout { gap: 12px; padding: 12px; }
    .cover { width: 74px; height: 58px; }
    .track { gap: 3px; flex-wrap: wrap; }
    .info strong { font-size: 14px; }
    .details { --play-size: 36px; }
    .timeline { margin-top: 4px; }

    .volume { order: 1; width: 100%; }
    .sound { height: 28px; }
  }
  @container (max-width: 275px) { .cover { display: none; } }
  @container (max-width: 165px) {
    .source, .timeline { display: none; }
    .track { flex-direction: column-reverse; }
    .info { max-width: 100%; }
  }
</style>
