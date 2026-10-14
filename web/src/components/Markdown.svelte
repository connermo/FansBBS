<script>
  import { renderMarkdown, highlightCode } from '../lib/markdown.js'
  import { navigate } from '../lib/router.svelte.js'

  let { source } = $props()

  let root
  const html = $derived(renderMarkdown(source))

  $effect(() => {
    html
    highlightCode(root)
  })
</script>

<!-- A mention opens the user's page in place, like the site's own links. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
  class="markdown"
  bind:this={root}
  onclick={(event) => {
    const mention = event.target.closest?.('a[data-mention]')
    if (!mention || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    navigate(mention.getAttribute('href'))
  }}
>{@html html}</div>

<style>
  .markdown :global(a[data-mention]) {
    font-weight: 600;
    text-decoration: none;
  }
</style>
