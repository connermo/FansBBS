<script>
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

<Dialog bind:open {onclosed} title={start.editing ? '编辑链接' : '插入链接'}>
  <form onsubmit={submit}>
    <label class="field">
      <span>链接地址</span>
      <input
        class="input"
        bind:this={input}
        bind:value={href}
        inputmode="url"
        autocomplete="off"
        spellcheck="false"
        placeholder="粘贴网址，例如 https://github.com/torvalds/linux"
        aria-invalid={wrong}
      />
    </label>

    <div class="modes" role="radiogroup" aria-label="显示为">
      <button type="button" role="radio" aria-checked={mode === 'card'} class:on={mode === 'card'} disabled={mail} onclick={() => (mode = 'card')}>
        <LayoutPanelLeft size={15} /> 卡片
      </button>
      <button type="button" role="radio" aria-checked={mode === 'text'} class:on={mode === 'text'} onclick={() => (mode = 'text')}>
        <TextCursor size={15} /> 文字链接
      </button>
    </div>

    {#if mode === 'text' || mail}
      <label class="field">
        <span>显示的文字</span>
        <input
          class="input"
          bind:value={text}
          oninput={() => (ownText = true)}
          maxlength="200"
          placeholder={found?.title || '留空则显示链接地址'}
        />
      </label>
    {/if}

    <div class="preview" aria-live="polite">
      <span class="caption">预览</span>
      {#if wrong}
        <p class="note bad"><CircleAlert size={14} /> 请填写以 http://、https:// 或 mailto: 开头的完整链接</p>
      {:else if !valid}
        <p class="note">填好链接后，这里会显示帖子里的样子。</p>
      {:else if asCard && video}
        <div class="video">
          <span class="badge {video.site}">{videoSites[video.site].name}</span>
          {#if found?.image_url}<img src={found.image_url} alt="" />{/if}
          <span class="vtitle">{found?.title ?? videoSites[video.site].label}</span>
        </div>
        <p class="note">视频链接会显示成可以点击播放的视频卡片。</p>
      {:else if asCard && found?.status === 'ok'}
        <div class="markdown" use:card={found}></div>
      {:else if asCard && looking}
        <div class="skeleton" aria-label="正在获取预览">
          <span class="lines"><i style="width: 30%"></i><i style="width: 80%"></i><i style="width: 60%"></i></span>
          <span class="pic"></span>
        </div>
      {:else if asCard}
        <div class="markdown"><a href={link} target="_blank" rel="noopener noreferrer nofollow ugc">{link}</a></div>
        <p class="note">暂时取不到这个网页的预览，会先显示成链接；取到之后自动变成卡片。</p>
      {:else}
        <p class="markdown sample">……详见 <a href={link} target="_blank" rel="noopener noreferrer nofollow ugc">{words}</a>。</p>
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
          }}>移除链接</button
        >
      {/if}
      <span class="gap"></span>
      <button class="btn" type="button" onclick={() => (open = false)}>取消</button>
      <button class="btn primary" disabled={!valid}>{start.editing ? '更新' : '插入'}</button>
    </div>
  </form>
</Dialog>

<style>
  .field {
    margin-bottom: 12px;
  }

  .modes {
    display: inline-flex;
    gap: 2px;
    margin-bottom: 14px;
    padding: 3px;
    border-radius: 9px;
    background: var(--tint);
  }

  .modes button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
    cursor: pointer;
    transition:
      background 0.15s,
      color 0.15s;
  }

  .modes button.on {
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 1px 2px rgb(0 0 0 / 12%);
  }

  .modes button:disabled {
    opacity: 0.4;
    cursor: default;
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
