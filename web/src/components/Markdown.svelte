<script>
  import { renderMarkdown, highlightCode } from '../lib/markdown.js'
  import { navigate } from '../lib/router.svelte.js'
  import { openViewer } from '../lib/ui.svelte.js'
  import { playVideo } from '../lib/embeds.js'
  import { loadLinkCards } from '../lib/linkcards.js'
  import { copyText } from '../lib/browser.js'

  let { source } = $props()

  let root
  const html = $derived(renderMarkdown(source))

  $effect(() => {
    html
    highlightCode(root)
    loadLinkCards(root)
    addCopyButtons(root)
  })

  // Each block of code has a button to copy it.
  function addCopyButtons(node) {
    for (const pre of node.querySelectorAll('pre')) {
      if (!pre.querySelector('code') || pre.querySelector(':scope > .code-copy')) continue
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'code-copy'
      button.dataset.codeCopy = ''
      button.textContent = '复制'
      button.setAttribute('aria-label', '复制代码')
      pre.append(button)
    }
  }

  async function copyCode(button) {
    const code = button.closest('pre')?.querySelector('code')
    if (!code) return
    await copyText(code.innerText.replace(/\n$/, ''))
    button.textContent = '已复制'
    setTimeout(() => (button.textContent = '复制'), 1500)
  }
</script>

<!-- A mention opens the user's page in place, like the site's own links; an
     image, not one a link is around, opens with the others here full screen;
     a video card loads its player. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
  class="markdown"
  bind:this={root}
  onclick={(event) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    const copy = event.target.closest?.('[data-code-copy]')
    if (copy && root.contains(copy)) {
      copyCode(copy)
      return
    }
    const play = event.target.closest?.('[data-video-play]')
    if (play && root.contains(play)) {
      playVideo(play.closest('figure[data-video]'))
      return
    }
    const mention = event.target.closest?.('a[data-mention]')
    if (mention) {
      event.preventDefault()
      navigate(mention.getAttribute('href'))
      return
    }
    if (event.target.tagName === 'IMG' && !event.target.closest('a')) {
      const images = [...root.querySelectorAll('img')].filter((img) => !img.closest('a'))
      openViewer(
        images.map((img) => ({ src: img.getAttribute('src'), original: img.dataset.original ?? img.getAttribute('src'), alt: img.alt, el: img })),
        images.indexOf(event.target),
      )
    }
  }}
>{@html html}</div>

<style>
  .markdown :global(img:not(a img)) {
    cursor: zoom-in;
  }

  .markdown :global(pre:has(> .code-copy)) {
    position: relative;
  }

  .markdown :global(.code-copy) {
    position: absolute;
    top: 6px;
    right: 6px;
    padding: 2px 8px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    color: var(--muted);
    font: inherit;
    font-family: var(--font, inherit);
    font-size: var(--font-size-caption, 11px);
    line-height: 18px;
    opacity: 0;
    cursor: pointer;
    user-select: none;
    transition: opacity 0.12s;
  }

  .markdown :global(pre:hover > .code-copy),
  .markdown :global(.code-copy:focus-visible) {
    opacity: 1;
  }

  .markdown :global(.code-copy:hover) {
    color: var(--text);
  }

  /* Touch screens cannot reveal controls on hover. Reserve a toolbar row
     so the always available copy button never covers the first code line. */
  @media (hover: none), (max-width: 767px) {
    .markdown :global(pre:has(> .code-copy)) {
      padding-top: 42px;
    }

    .markdown :global(.code-copy) {
      opacity: 1;
    }
  }

  .markdown :global(a[data-mention]) {
    font-weight: 600;
    text-decoration: none;
  }
</style>
