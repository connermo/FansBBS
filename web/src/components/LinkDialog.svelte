<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Asks for a link and how it is to show, with a preview of either: a card
  // on a line of its own, made of what the server finds at the link, or the
  // link's words in the text.
  import LayoutPanelLeft from '@lucide/svelte/icons/panel-top'
  import TextCursor from '@lucide/svelte/icons/text-cursor-input'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import Dialog from './Dialog.svelte'
  import { parseVideo, videoSites } from '../lib/embeds.js'
  import { linkPreview, linkCard } from '../lib/linkcards.js'

  // start is what the dialog opens with: { href, text, mode, editing }.
  // oninsert receives { href, text, mode }; onremove takes the link away.
  let { open = $bindable(false), onclosed, start = {}, oninsert, onremove } = $props()

  let href = $state('')
  let text = $state('')
  let mode = $state('card')
  // The words were typed, not taken from the page.
  let ownText = $state(false)
  let input = $state()
  let found = $state(null)
  let looking = $state(false)

  $effect(() => {
    if (!open) return
    href = start.href ?? ''
    text = start.text ?? ''
    ownText = !!start.text && start.text !== start.href
    mode = start.mode ?? 'card'
    setTimeout(() => {
      input?.focus()
      input?.select()
    })
  })

  const link = $derived(href.trim())
  const web = $derived.by(() => {
    try {
      const url = new URL(link)
      return (url.protocol === 'https:' || url.protocol === 'http:') && url.hostname.includes('.') && !/\s/.test(link)
    } catch {
      return false
    }
  })
  const mail = $derived(/^mailto:\S+@\S+$/i.test(link))
  const valid = $derived(web || mail)
  const video = $derived(web ? parseVideo(link) : null)
  const wrong = $derived(!!link && !valid && link !== 'https://')
  const asCard = $derived(mode === 'card' && web)

  // What the server found, asked for once typing stops.
  $effect(() => {
    found = null
    looking = false
    if (!web) return
    const asked = link
    looking = true
    const timer = setTimeout(async () => {
      const item = await linkPreview(asked)
      if (asked !== link) return
      found = item
      looking = false
      if (item?.title && !ownText) text = item.title
    }, 300)
    return () => clearTimeout(timer)
  })

  const words = $derived(text.trim() || found?.title || link)

  // Shows the card the post will show, built the same way.
  function card(node, item) {
    const draw = (item) => node.replaceChildren(linkCard(link, item))
    draw(item)
    return { update: draw }
  }

  function submit(event) {
    event.preventDefault()
    if (!valid) return
    oninsert?.({ href: link, text: words, mode: asCard ? 'card' : 'text' })
    open = false
  }
</script>

<Dialog bind:open {onclosed} title={start.editing ? tr('编辑链接') : tr('插入链接')}>
  <form onsubmit={submit}>
    <label class="field">
      <span>{tr('链接地址')}</span>
      <input
        class="input"
        bind:this={input}
        bind:value={href}
        inputmode="url"
        autocomplete="off"
        spellcheck="false"
        placeholder={tr('粘贴网址，例如 https://github.com/torvalds/linux')}
        aria-invalid={wrong}
      />
    </label>

    <div class="modes tab-strip" role="radiogroup" aria-label={tr('显示为')}>
      <button class="tab-item" type="button" role="radio" aria-checked={mode === 'card'} class:on={mode === 'card'} disabled={mail} onclick={() => (mode = 'card')}>
        <LayoutPanelLeft size={15} /> {tr('卡片')}
      </button>
      <button class="tab-item" type="button" role="radio" aria-checked={mode === 'text'} class:on={mode === 'text'} onclick={() => (mode = 'text')}>
        <TextCursor size={15} /> {tr('文字链接')}
      </button>
    </div>

    {#if mode === 'text' || mail}
      <label class="field">
        <span>{tr('显示的文字')}</span>
        <input
          class="input"
          bind:value={text}
          oninput={() => (ownText = true)}
          maxlength="200"
          placeholder={found?.title || tr('留空则显示链接地址')}
        />
      </label>
    {/if}

    <div class="preview" aria-live="polite">
      <span class="caption">{tr('预览')}</span>
      {#if wrong}
        <p class="note bad"><CircleAlert size={14} /> {tr('请填写以 http://、https:// 或 mailto: 开头的完整链接')}</p>
      {:else if !valid}
        <p class="note">{tr('填好链接后，这里会显示帖子里的样子。')}</p>
      {:else if asCard && video}
        <div class="video">
          <span class="badge {video.site}">{videoSites[video.site].name}</span>
          {#if found?.image_url}<img src={found.image_url} alt="" />{/if}
          <span class="vtitle">{found?.title ?? videoSites[video.site].label}</span>
        </div>
        <p class="note">{tr('视频链接会显示成可以点击播放的视频卡片。')}</p>
      {:else if asCard && found?.status === 'ok'}
        <div class="markdown" use:card={found}></div>
      {:else if asCard && looking}
        <div class="skeleton" aria-label={tr('正在获取预览')}>
          <span class="lines"><i style="width: 30%"></i><i style="width: 80%"></i><i style="width: 60%"></i></span>
          <span class="pic"></span>
        </div>
      {:else if asCard}
        <div class="markdown"><a href={link} target="_blank" rel="noopener noreferrer nofollow ugc">{link}</a></div>
        <p class="note">{tr('暂时取不到这个网页的预览，会先显示成链接；取到之后自动变成卡片。')}</p>
      {:else}
        <p class="markdown sample">{tr('……详见')} <a href={link} target="_blank" rel="noopener noreferrer nofollow ugc">{words}</a>。</p>
      {/if}
    </div>

    <div class="actions">
      {#if start.editing}
        <button
          class="btn plain danger-text"
          type="button"
          onclick={() => {
            onremove?.()
            open = false
          }}>{tr('移除链接')}</button
        >
      {/if}
      <span class="gap"></span>
      <button class="btn" type="button" onclick={() => (open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={!valid}>{start.editing ? tr('更新') : tr('插入')}</button>
    </div>
  </form>
</Dialog>

<style>
 .modes { margin-bottom:14px; }
  .field {
    margin-bottom: 12px;
  }





  .preview {
    padding: 12px;
    border-radius: 10px;
    background: var(--bg);
  }

  .caption {
    display: block;
    margin-bottom: 8px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    letter-spacing: 0.05em;
  }

  .preview .markdown {
    margin: 0;
  }

  .preview :global(a[data-card]) {
    animation: show 0.25s ease-out;
  }

  .sample {
    word-break: break-all;
  }

  .note {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 0 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .note:first-child,
  .caption + .note {
    margin-top: 0;
  }

  .note.bad {
    color: var(--danger);
  }

  .skeleton {
    display: flex;
    gap: 14px;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .skeleton .lines {
    display: flex;
    flex: 1;
    flex-direction: column;
    justify-content: center;
    gap: 8px;
  }

  .skeleton i,
  .skeleton .pic {
    display: block;
    height: 10px;
    border-radius: 4px;
    background: linear-gradient(90deg, var(--tint), var(--selected), var(--tint));
    background-size: 200% 100%;
    animation: sweep 1.2s linear infinite;
  }

  .skeleton .pic {
    width: 96px;
    height: 64px;
    border-radius: 6px;
  }

  .video {
    position: relative;
    display: flex;
    overflow: hidden;
    align-items: flex-end;
    aspect-ratio: 16 / 9;
    max-height: 180px;
    border-radius: var(--radius);
    background: linear-gradient(135deg, #27272a, #18181b);
    color: #f4f4f5;
  }

  .video img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .video .vtitle {
    position: relative;
    width: 100%;
    padding: 24px 12px 10px;
    background: linear-gradient(transparent, rgb(0 0 0 / 70%));
    font-size: var(--font-size-secondary, 13px);
    font-weight: 600;
  }

  .badge {
    position: absolute;
    z-index: 1;
    top: 8px;
    left: 8px;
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

  .actions {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-top: 16px;
  }

  .gap {
    flex: 1;
  }

  .danger-text {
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
      transform: translateY(2px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .skeleton i,
    .skeleton .pic,
    .preview :global(a[data-card]) {
      animation: none;
    }
  }
</style>
