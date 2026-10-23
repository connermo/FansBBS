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

  .markdown :global(a[data-mention]) {
    font-weight: 600;
    text-decoration: none;
  }
</style>
