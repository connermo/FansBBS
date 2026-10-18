<script>
  // The images of a post or reply full screen, as Discourse shows them: one
  // at a time, fitted to the screen, the others a key, a button or a swipe
  // away. Clicking the image, or tapping it twice, zooms in to drag about;
  // the wheel or two fingers zoom further; a single tap closes. It grows out of the picture clicked,
  // and shrinks back into the one shown when it closes.
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Download from '@lucide/svelte/icons/download'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import X from '@lucide/svelte/icons/x'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'
  import { tick, untrack } from 'svelte'
  import { api } from '../lib/api.js'
  import { previewSide } from '../lib/markdown.js'
  import { formatBytes } from '../lib/format.js'
  import { findOriginal, keepOriginal, keptOriginal } from '../lib/originals.js'
  import { viewer } from '../lib/ui.svelte.js'

  const open = $derived(viewer.images.length > 0)
  const image = $derived(viewer.images[viewer.index])
  const many = $derived(viewer.images.length > 1)

  // scale 0 fits the image to the screen; otherwise it is times its own size,
  // moved by x and y from the middle.
  let scale = $state(0)
  let x = $state(0)
  let y = $state(0)
  let natural = $state({ width: 0, height: 0 })
  let frame = $state()

  // What the fitted image is scaled by, so zooming starts from what is seen.
  // On a phone it meets the screen's edges; elsewhere a margin is kept.
  const phone = () => matchMedia('(max-width: 767px)').matches
  const fitted = $derived.by(() => {
    if (!natural.width || !frame) return 1
    const margin = phone() ? 0 : 32
    return Math.min(1, (frame.clientWidth - margin) / natural.width, (frame.clientHeight - margin) / natural.height)
  })

  function reset() {
    scale = 0
    x = y = 0
  }

  const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches
  const opening = { duration: 260, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' }
  const closingTiming = { duration: 240, easing: 'cubic-bezier(0.4, 0, 0.2, 1)', fill: 'forwards' }
  // What fades with the backdrop; the image stays solid as it moves.
  const chrome = (root) => root?.querySelectorAll('.backdrop, .bar, .caption, .nav') ?? []
  let overlay = $state()
  let shown = $state()
  let closing = false

  // The move from a picture in the page to where the image is, as a transform.
  function from(el, to) {
    const a = el?.isConnected && el.getBoundingClientRect()
    if (!a || !a.width || a.bottom < 0 || a.top > innerHeight) return null
    const s = a.width / to.width
    return `translate(${a.left + a.width / 2 - (to.left + to.width / 2)}px, ${a.top + a.height / 2 - (to.top + to.height / 2)}px) scale(${s})`
  }

  // Opening: the backdrop fades in as the image grows out of the picture.
  function enter(node) {
    if (still()) return
    // Bound only after the image is in, so found from it.
    for (const el of chrome(node.closest('.viewer'))) el.animate([{ opacity: 0 }, { opacity: 1 }], opening)
    const grow = () => {
      const start = from(image?.el, node.getBoundingClientRect())
      node.animate(start ? [{ transform: start }, { transform: 'none' }] : [{ transform: 'scale(0.92)', opacity: 0 }, { transform: 'none', opacity: 1 }], opening)
    }
    if (node.complete && node.naturalWidth) grow()
    else node.addEventListener('load', grow, { once: true })
  }

  async function close() {
    clearTimeout(tapTimer)
    if (closing) return
    closing = true
    covering = false
    if (!still() && shown && overlay) {
      // A zoomed image goes back from where it is, not from fitted first.
      const now = shown.style.transform || 'none'
      shown.style.transition = 'none'
      reset()
      await tick()
      const end = from(image?.el, shown.getBoundingClientRect())
      for (const el of chrome(overlay)) el.animate([{ opacity: 1 }, { opacity: 0 }], closingTiming)
      const move = shown.animate(end ? [{ transform: now }, { transform: end }] : [{ transform: now }, { transform: 'scale(0.92)', opacity: 0 }], closingTiming)
      await move.finished.catch(() => {})
    }
    viewer.images = []
    reset()
    closing = false
  }

  function go(step) {
    if (!many) return
    viewer.index = (viewer.index + step + viewer.images.length) % viewer.images.length
    lastTap = null
    swipe = 0
    reset()
  }

  // Zooming keeps the point under the pointer where it is.
  function zoomTo(next, cx = 0, cy = 0) {
    const from = scale || fitted
    next = Math.min(8, Math.max(fitted, next))
    if (next <= fitted + 0.001) return reset()
    x = cx - ((cx - x) * next) / from
    y = cy - ((cy - y) * next) / from
    scale = next
  }

  // From the middle of the frame, where the image is placed.
  // During a gesture the frame's box is the one measured at its start:
  // measuring it on each move, after the image was moved, would make the
  // browser lay the page out again every time.
  let box = null
  function offset(event) {
    const b = box ?? frame.getBoundingClientRect()
    return [event.clientX - b.left - b.width / 2, event.clientY - b.top - b.height / 2]
  }

  // One finger or the mouse drags, two pinch. A click on the image without a
  // drag toggles between fitted and the image's own size; one on the
  // backdrop closes, unless it ends a drag or a pinch.
  const fingers = new Map()
  let drag = null
  let pinch = null
  let swallow = false
  // A finger's last tap on the image, for telling a double tap.
  let lastTap = null
  // A single tap closes once it is clear no second one follows.
  let tapTimer
  // Fitted, the row of images follows a finger sideways, by swipe pixels.
  let swipe = $state(0)
  // While a finger drags or two pinch, the image keeps up with them, with
  // no easing; otherwise every change of zoom eases into place.
  let held = $state(false)

  function startDrag(event, onImage) {
    drag = { sx: event.clientX, sy: event.clientY, x, y, moved: false, onImage, id: event.pointerId }
  }

  function startPinch() {
    const [a, b] = [...fingers.values()]
    const mid = offset({ clientX: (a.clientX + b.clientX) / 2, clientY: (a.clientY + b.clientY) / 2 })
    pinch = { distance: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) || 1, scale: scale || fitted, mid, x, y }
    drag = null
  }

  function down(event) {
    if (event.button !== 0 || event.target.closest('button')) return
    clearTimeout(tapTimer)
    swallow = false
    frame.setPointerCapture(event.pointerId)
    fingers.set(event.pointerId, event)
    if (fingers.size === 1) box = frame.getBoundingClientRect()
    if (fingers.size === 2) startPinch()
    else if (fingers.size === 1) startDrag(event, event.target === shown)
  }

  // Moves come faster than the screen is drawn on some phones: what they
  // change is put on the screen once a frame.
  let frameRequest = 0
  let latest = null
  function move(event) {
    if (!fingers.has(event.pointerId)) return
    fingers.set(event.pointerId, event)
    latest = event
    frameRequest ||= requestAnimationFrame(() => {
      frameRequest = 0
      if (latest) follow(latest)
    })
  }

  // Applies what has been asked by moves so far, before a gesture ends.
  function flush() {
    cancelAnimationFrame(frameRequest)
    frameRequest = 0
    if (latest) follow(latest)
    latest = null
  }

  function follow(event) {
    if (!fingers.has(event.pointerId)) return
    if (pinch && fingers.size >= 2) {
      held = true
      // The point of the image first between the fingers stays between them.
      const [a, b] = [...fingers.values()]
      const mid = offset({ clientX: (a.clientX + b.clientX) / 2, clientY: (a.clientY + b.clientY) / 2 })
      const next = Math.min(8, pinch.scale * (Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) / pinch.distance))
      if (next <= fitted + 0.001) return reset()
      x = mid[0] - ((pinch.mid[0] - pinch.x) * next) / pinch.scale
      y = mid[1] - ((pinch.mid[1] - pinch.y) * next) / pinch.scale
      scale = next
      return
    }
    if (!drag || drag.id !== event.pointerId) return
    const dx = event.clientX - drag.sx
    const dy = event.clientY - drag.sy
    if (Math.abs(dx) + Math.abs(dy) > 4) drag.moved = held = true
    if (scale) {
      x = drag.x + dx
      y = drag.y + dy
    } else if (drag.moved) {
      // Past the first or the last, it stretches less the further it is
      // pulled, as a phone's photos do, and springs back.
      swipe = Math.abs(dx) > Math.abs(dy) ? (canGo(dx < 0 ? 1 : -1) ? dx : stretch(dx)) : 0
    }
  }

  // Swipes stop at the ends; the buttons and keys go round.
  const canGo = (step) => viewer.index + step >= 0 && viewer.index + step < viewer.images.length

  function stretch(dx) {
    const width = (box ?? frame.getBoundingClientRect()).width
    return Math.sign(dx) * (1 - 1 / ((Math.abs(dx) * 0.55) / width + 1)) * width
  }

  // The image shown and those either side of it sit in a row, edge to
  // edge, and move together: swiped, the next is already there beside it,
  // fetched and decoded. Moving on, the row slides by one place and the
  // next is then the one shown, where it already is.
  const gap = 0
  let frameWidth = $state(0)
  const slots = $derived(
    open ? [-1, 0, 1].map((at) => ({ at, i: viewer.index + at, ...viewer.images[viewer.index + at] })).filter((slot) => slot.src) : [],
  )
  let sliding = false

  function swipeTo(step) {
    if (sliding) return
    if (still()) return go(step)
    sliding = true
    swipe = -step * (frameWidth + gap)
    setTimeout(() => {
      sliding = false
      go(step)
    }, 260)
  }

  function up(event) {
    if (!fingers.has(event.pointerId)) return
    flush()
    fingers.delete(event.pointerId)
    if (fingers.size === 0) {
      box = null
      held = false
    }
    if (pinch) {
      // The finger left on drags on from where it is, as moved.
      swallow = true
      pinch = null
      const [rest] = fingers.values()
      if (rest) {
        startDrag(rest, false)
        drag.moved = true
      }
      return
    }
    if (!drag || drag.id !== event.pointerId) return
    const { moved, onImage, sx, sy } = drag
    drag = null
    const dx = event.clientX - sx
    const dy = event.clientY - sy
    // Caught by the frame, the click that follows is the frame's.
    if (moved || onImage) swallow = true
    if (!scale && moved) {
      // Swipes, fitted: sideways for the next or last, down to close.
      if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) && canGo(dx < 0 ? 1 : -1)) return swipeTo(dx < 0 ? 1 : -1)
      swipe = 0
      if (dy > 80 && dy > Math.abs(dx)) close()
      return
    }
    // A finger's tap beside the image closes, without waiting on the click
    // a browser may or may not make of it.
    if (!moved && !onImage && event.pointerType === 'touch') {
      swallow = true
      return close()
    }
    if (moved || !onImage) return
    // A finger zooms with a double tap, into where it taps, as in a phone's
    // photos; a single tap, once no second one follows, closes.
    if (event.pointerType === 'touch') {
      const tap = { time: event.timeStamp, x: event.clientX, y: event.clientY }
      const double = lastTap && tap.time - lastTap.time < 300 && Math.hypot(tap.x - lastTap.x, tap.y - lastTap.y) < 40
      lastTap = double ? null : tap
      if (!double) {
        tapTimer = setTimeout(() => {
          lastTap = null
          close()
        }, 300)
        return
      }
      if (scale) reset()
      else zoomTo(fitted * 2.5, ...offset(event))
      return
    }
    if (scale) reset()
    else zoomTo(1 > fitted ? 1 : fitted * 2, ...offset(event))
  }

  function cancel(event) {
    cancelAnimationFrame(frameRequest)
    frameRequest = 0
    latest = null
    fingers.delete(event.pointerId)
    if (fingers.size === 0) box = null
    drag = pinch = null
    held = false
    swipe = 0
  }

  function clickFrame(event) {
    if ((event.target === frame || event.target.classList.contains('slot')) && !swallow) close()
    swallow = false
  }

  function wheel(event) {
    event.preventDefault()
    zoomTo((scale || fitted) * (event.deltaY < 0 ? 1.2 : 1 / 1.2), ...offset(event))
  }

  function key(event) {
    if (!open) return
    if (event.key === 'Escape') close()
    else if (event.key === 'ArrowRight') go(1)
    else if (event.key === 'ArrowLeft') go(-1)
    else if (event.key === '+' || event.key === '=') zoomTo((scale || fitted) * 1.5)
    else if (event.key === '-') zoomTo((scale || fitted) / 1.5)
    else if (event.key === '1') scale === 1 ? reset() : ((x = y = 0), zoomTo(1))
    else return
    event.preventDefault()
  }

  // The picture in the page is hidden while its image is out of it, so the
  // two are never seen at once.
  $effect(() => {
    const el = open ? image?.el : null
    if (!el) return
    el.style.visibility = 'hidden'
    return () => (el.style.visibility = '')
  })

  // Once it has opened, the page behind is not drawn at all, so that a
  // phone has only the viewer to put on the screen; it is back before the
  // viewer closes, for the picture to shrink back into.
  let covering = $state(false)
  $effect(() => {
    if (!open) return
    const timer = setTimeout(() => (covering = true), still() ? 0 : opening.duration + 40)
    return () => {
      clearTimeout(timer)
      covering = false
    }
  })
  $effect(() => {
    const page = document.querySelector('.shell')
    if (!page || !covering) return
    page.style.visibility = 'hidden'
    return () => (page.style.visibility = '')
  })

  // Focus goes in when it opens, and the page behind does not scroll.
  $effect(() => {
    if (!open) return
    const before = document.activeElement
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    // On the viewer itself, so that no button is ringed as if tabbed to.
    tick().then(() => overlay?.focus())
    return () => {
      document.body.style.overflow = overflow
      before?.focus?.()
    }
  })

  // Only the first image grows out of the page; the others just appear.
  let entered = false
  function enterOnce(node, at) {
    if (at !== 0) return
    if (!entered) enter(node)
    entered = true
  }

  // The image shown, and its size, follow the row as it moves on.
  $effect(() => {
    viewer.index
    if (!open) return
    tick().then(() => {
      shown = frame?.querySelector('.slot.current img')
      if (shown?.complete && shown.naturalWidth) natural = { width: shown.naturalWidth, height: shown.naturalHeight }
    })
  })
  $effect(() => {
    if (!open) entered = false
  })

  // An image is shown through its smaller copy, its original fetched when
  // asked for: by image, how far along it is, then where it is kept.
  let originals = $state({})
  // The originals' sizes, by address.
  let sizes = $state({})
  const fetched = $derived(originals[viewer.index])
  // A copy no larger than the server makes them was made smaller; once its
  // original has been fetched, that is shown instead, here on.
  const reduced = $derived(
    !!image && image.original !== image.src && !fetched?.url && !keptOriginal(image.original) && Math.max(natural.width, natural.height) >= previewSide,
  )
  const shownSrc = (slot) => originals[slot.i]?.url ?? keptOriginal(slot.original) ?? slot.src

  // An original kept in the browser's storage from an earlier visit.
  $effect(() => {
    for (const slot of slots) {
      if (slot.original === slot.src || keptOriginal(slot.original) || untrack(() => originals[slot.i])) continue
      findOriginal(slot.original).then((url) => {
        if (url && viewer.images[slot.i]?.original === slot.original) originals[slot.i] = { url }
      })
    }
  })

  $effect(() => {
    const original = reduced ? image.original : null
    const hash = original?.match(/^\/media\/([0-9a-f]{64})\./)?.[1]
    if (!hash || untrack(() => original in sizes)) return
    sizes[original] = 0
    api('GET', `/api/v1/media/${hash}`)
      .then((info) => (sizes[original] = info.size))
      .catch(() => {})
  })

  async function showOriginal(i) {
    const img = viewer.images[i]
    const stop = new AbortController()
    originals[i] = { progress: 0, stop }
    try {
      const res = await fetch(img.original, { signal: stop.signal })
      if (!res.ok || !res.body) throw new Error(String(res.status))
      const total = Number(res.headers.get('Content-Length')) || sizes[img.original] || 0
      const reader = res.body.getReader()
      const chunks = []
      let got = 0
      for (;;) {
        const { done, value } = await reader.read()
        if (done) break
        chunks.push(value)
        got += value.length
        if (total && originals[i]) originals[i].progress = Math.min(0.99, got / total)
      }
      if (!originals[i]) return
      const url = await keepOriginal(img.original, new Blob(chunks, { type: res.headers.get('Content-Type') ?? '' }))
      // Decoded before it takes the copy's place, so that it is there, at
      // its own size, the moment it does.
      const probe = new Image()
      probe.src = url
      await probe.decode().catch(() => {})
      if (!originals[i]) return
      originals[i] = { url }
      if (i === viewer.index) natural = { width: probe.naturalWidth, height: probe.naturalHeight }
    } catch (err) {
      // Where it cannot be read as it comes, it is just shown.
      if (err.name !== 'AbortError' && originals[i]) originals[i] = { url: img.original }
    }
    if (i === viewer.index) reset()
  }

  // Closing stops what is still coming; what came is kept for next time.
  $effect(() => {
    if (open) return
    untrack(() => {
      for (const o of Object.values(originals)) o.stop?.abort()
      originals = {}
    })
  })

  const fileName = (src) => decodeURIComponent(new URL(src, location.href).pathname.split('/').pop() || 'image')
</script>

<svelte:window onkeydown={key} />

{#if open && image}
  <div class="viewer" role="dialog" aria-modal="true" aria-label="查看图片" tabindex="-1" bind:this={overlay}>
    <div class="backdrop"></div>
    <div class="bar">
      <span class="count">{#if many}{viewer.index + 1} / {viewer.images.length}{/if}</span>
      <span class="tools">
        <button aria-label="缩小" title="缩小（-）" disabled={!scale} onclick={() => zoomTo((scale || fitted) / 1.5)}><ZoomOut size={18} /></button>
        <button aria-label="放大" title="放大（+）" onclick={() => zoomTo((scale || fitted) * 1.5)}><ZoomIn size={18} /></button>
        <button
          class="actual"
          aria-label="原始大小"
          aria-pressed={scale === 1 || (!scale && fitted >= 1)}
          title={fitted >= 1 ? '已是原始大小' : '原始大小（1）'}
          disabled={fitted >= 1}
          onclick={() => (scale === 1 ? reset() : ((x = y = 0), zoomTo(1)))}>1:1</button
        >
        <a href={image.original ?? image.src} target="_blank" rel="noopener" aria-label="打开原图" title="打开原图"><ExternalLink size={18} /></a>
        <a href={image.original ?? image.src} download={fileName(image.original ?? image.src)} aria-label="下载" title="下载"><Download size={18} /></a>
        <button aria-label="关闭" title="关闭（Esc）" onclick={close}><X size={20} /></button>
      </span>
    </div>

    <!-- The backdrop closes; the frame takes drags, pinches and the wheel,
         wherever the fingers land. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div
      class="frame"
      bind:this={frame}
      bind:clientWidth={frameWidth}
      onclick={clickFrame}
      onwheel={wheel}
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={cancel}>
      {#each slots as slot (slot.i)}
        <!-- Until the frame is measured, the ones beside would sit under it. -->
        <div
          class="slot"
          class:current={slot.at === 0}
          class:held
          style:transform="translateX({slot.at * (frameWidth + gap) + swipe}px)"
          style:visibility={slot.at && !frameWidth ? 'hidden' : null}
        >
          <img
            use:enterOnce={slot.at}
            src={shownSrc(slot)}
            alt={slot.alt}
            class:zoomed={slot.at === 0 && scale > 0}
            draggable="false"
            class:held
            style:transform={slot.at === 0 && scale ? `translate(${x}px, ${y}px) scale(${scale / fitted})` : null}
            onload={(event) => slot.at === 0 && (natural = { width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight })}
          />
        </div>
      {/each}
      {#if many}
        <button class="nav prev" aria-label="上一张" title="上一张（←）" onclick={() => go(-1)}><ChevronLeft size={28} /></button>
        <button class="nav next" aria-label="下一张" title="下一张（→）" onclick={() => go(1)}><ChevronRight size={28} /></button>
      {/if}
    </div>

    <!-- Always there, and as tall whatever it holds, so that the image does
         not move when the button for the original turns up. -->
    <p class="caption">
      {#if image.alt}<span class="alt">{image.alt}</span>{/if}
      {#if reduced}
        <button class="original" disabled={!!fetched} onclick={() => showOriginal(viewer.index)}>
          {#if fetched}原图 {Math.round(fetched.progress * 100)}%{:else}查看原图{#if sizes[image.original]}（{formatBytes(sizes[image.original])}）{/if}{/if}
        </button>
      {/if}
    </p>
  </div>
{/if}

<style>
  .viewer:focus {
    outline: none;
  }

  .viewer {
    position: fixed;
    z-index: 100;
    inset: 0;
    display: flex;
    flex-direction: column;
    color: #fff;
    user-select: none;
  }

  .backdrop {
    position: absolute;
    inset: 0;
    background: rgb(12 12 14);
  }

  .bar,
  .frame,
  .caption {
    position: relative;
  }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    justify-content: space-between;
    height: 52px;
    padding: 0 12px 0 20px;
  }

  .count {
    color: rgb(255 255 255 / 70%);
    font-size: 14px;
    font-variant-numeric: tabular-nums;
  }

  .tools {
    display: flex;
    gap: 4px;
  }

  .tools button,
  .tools a,
  .nav {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 38px;
    height: 38px;
    border: 0;
    border-radius: 999px;
    background: none;
    color: rgb(255 255 255 / 85%);
    cursor: pointer;
  }

  .tools button:hover,
  .tools a:hover,
  .nav:hover {
    background: rgb(255 255 255 / 12%);
    color: #fff;
  }

  .tools .actual {
    width: auto;
    padding: 0 10px;
    font-size: 13px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .tools .actual[aria-pressed='true'] {
    background: rgb(255 255 255 / 16%);
    color: #fff;
  }

  .tools button:disabled {
    opacity: 0.35;
    cursor: default;
  }

  .frame {
    position: relative;
    display: flex;
    flex: 1;
    min-height: 0;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    touch-action: none;
  }

  .slot {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: transform 0.25s cubic-bezier(0.2, 0.8, 0.2, 1);
    will-change: transform;
  }

  .slot.current {
    z-index: 1;
  }

  .slot.held {
    transition: none;
  }

  img {
    max-width: calc(100% - 32px);
    max-height: calc(100% - 32px);
    border-radius: 2px;
    cursor: zoom-in;
    transform-origin: center;
    transition: transform 0.25s cubic-bezier(0.2, 0.8, 0.2, 1);
    /* A layer of its own from the start, not made on the first move. */
    will-change: transform;
  }

  img.zoomed {
    cursor: grab;
  }

  img.held {
    transition: none;
  }

  @media (prefers-reduced-motion: reduce) {
    img,
    .slot {
      transition: none;
    }
  }

  img.zoomed:active {
    cursor: grabbing;
  }

  .nav {
    position: absolute;
    top: 50%;
    width: 48px;
    height: 48px;
    background: rgb(0 0 0 / 35%);
    transform: translateY(-50%);
  }

  .prev {
    left: 16px;
  }

  .next {
    right: 16px;
  }

  .caption {
    display: flex;
    flex: none;
    box-sizing: border-box;
    align-items: center;
    justify-content: center;
    gap: 12px;
    height: 58px;
    margin: 0;
    padding: 10px 20px 18px;
    color: rgb(255 255 255 / 80%);
    font-size: 14px;
    text-align: center;
  }

  .alt {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .original {
    flex: none;
    height: 30px;
    padding: 0 12px;
    border: 1px solid rgb(255 255 255 / 30%);
    border-radius: 15px;
    background: none;
    color: #fff;
    font: inherit;
    font-size: 13px;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
  }

  .original:disabled {
    cursor: default;
    opacity: 0.85;
  }

  @media (max-width: 767px) {
    .nav {
      display: none;
    }

    img {
      max-width: 100%;
      max-height: 100%;
      border-radius: 0;
    }
  }
</style>
