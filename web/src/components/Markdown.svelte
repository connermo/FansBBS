<script>
  import { renderMarkdown, highlightCode } from '../lib/markdown.js'
  import { navigate } from '../lib/router.svelte.js'
  import { openViewer } from '../lib/ui.svelte.js'
  import { playVideo } from '../lib/embeds.js'
  import { loadLinkCards } from '../lib/linkcards.js'

  let { source } = $props()

  let root
  const html = $derived(renderMarkdown(source))

  $effect(() => {
    html
    highlightCode(root)
    loadLinkCards(root)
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
    position: relative;
    overflow: hidden;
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

  /* The cover, darkened under the words. */
  .markdown :global([data-video-play] img[data-video-cover]) {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    border-radius: 0;
    cursor: pointer;
  }

  .markdown :global([data-video-play]:has(img[data-video-cover])::before) {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 1;
    background: linear-gradient(to bottom, rgb(0 0 0 / 15%), rgb(0 0 0 / 65%));
  }

  .markdown :global([data-video-play] > :not(img)) {
    position: relative;
    z-index: 2;
  }

  .markdown :global([data-video-dressed] [data-video-label]) {
    max-width: 85%;
    padding: 0 12px;
    font-size: 15px;
    line-height: 1.4;
    text-align: center;
    text-shadow: 0 1px 3px rgb(0 0 0 / 60%);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .markdown :global([data-video-dressed] [data-video-note]) {
    color: #e4e4e7;
    text-shadow: 0 1px 2px rgb(0 0 0 / 60%);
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

  .markdown :global([data-link-card]) {
    margin: 0 0 1em;
    max-width: 640px;
  }

  .markdown :global(a[data-card]) {
    display: flex;
    gap: 14px;
    align-items: center;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--text);
    text-decoration: none;
    line-height: 1.5;
    transition: border-color 0.15s, background 0.15s;
  }

  .markdown :global(a[data-card]:hover) {
    border-color: var(--muted);
  }

  .markdown :global([data-card-text]) {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .markdown :global([data-card-site]) {
    overflow: hidden;
    color: var(--muted);
    font-size: 12px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .markdown :global([data-card-title]),
  .markdown :global([data-card-desc]) {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
  }

  .markdown :global([data-card-title]) {
    font-weight: 600;
  }

  .markdown :global([data-card-desc]) {
    color: var(--muted);
    font-size: 13px;
  }

  .markdown :global([data-card-meta]) {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    align-items: center;
    margin-top: 2px;
    color: var(--muted);
    font-size: 12px;
  }

  .markdown :global([data-card-state]),
  .markdown :global([data-card-label]) {
    padding: 0 8px;
    border-radius: 999px;
    line-height: 20px;
  }

  .markdown :global([data-card-label]) {
    background: var(--tint);
  }

  .markdown :global([data-card-state]) {
    color: #fff;
    font-weight: 600;
  }

  .markdown :global([data-card-state='open']) {
    background: #1f883d;
  }

  .markdown :global([data-card-state='merged']) {
    background: #8250df;
  }

  .markdown :global([data-card-state='closed']) {
    background: #cf222e;
  }

  .markdown :global([data-card-state='draft']) {
    background: #6e7781;
  }

  .markdown :global(img[data-card-image]) {
    flex-shrink: 0;
    object-fit: cover;
    border-radius: 6px;
    background: var(--tint);
  }

  .markdown :global(img[data-card-image][data-shape='cover']) {
    width: 132px;
    height: 88px;
  }

  .markdown :global(img[data-card-image][data-shape='avatar']) {
    width: 56px;
    height: 56px;
    align-self: flex-start;
  }

  @media (max-width: 480px) {
    .markdown :global(img[data-card-image][data-shape='cover']) {
      width: 88px;
      height: 66px;
    }

    .markdown :global(img[data-card-image][data-shape='avatar']) {
      width: 40px;
      height: 40px;
    }
  }

  .markdown :global(a[data-mention]) {
    font-weight: 600;
    text-decoration: none;
  }
</style>
