<script>
  import { renderMarkdown, highlightCode } from '../lib/markdown.js'
  import { navigate } from '../lib/router.svelte.js'
  import { openViewer } from '../lib/ui.svelte.js'
  import { playVideo } from '../lib/embeds.js'

  let { source } = $props()

  let root
  const html = $derived(renderMarkdown(source))

  $effect(() => {
    html
    highlightCode(root)
  })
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

  .markdown :global(figure[data-video]) {
    margin: 12px 0;
    max-width: 640px;
  }

  .markdown :global([data-video-play]),
  .markdown :global(figure[data-video] iframe) {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 6px;
    width: 100%;
    aspect-ratio: 16 / 9;
    border: 0;
    border-radius: var(--radius);
    background: #18181b;
    color: #f4f4f5;
    font: inherit;
    cursor: pointer;
  }

  .markdown :global([data-video-play] svg) {
    padding: 14px 12px 14px 16px;
    border-radius: 50%;
    background: rgb(255 255 255 / 14%);
    box-sizing: content-box;
    transition: background 0.15s;
  }

  .markdown :global([data-video-play]:hover svg),
  .markdown :global([data-video-play]:focus-visible svg) {
    background: var(--accent);
  }

  .markdown :global([data-video-play]:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }

  .markdown :global([data-video-label]) {
    font-weight: 600;
  }

  .markdown :global([data-video-note]) {
    font-size: 12px;
    color: #a1a1aa;
  }

  .markdown :global(figure[data-video] figcaption) {
    margin-top: 4px;
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .markdown :global(figure[data-video] figcaption a) {
    color: var(--muted);
  }

  .markdown :global(a[data-mention]) {
    font-weight: 600;
    text-decoration: none;
  }
</style>
