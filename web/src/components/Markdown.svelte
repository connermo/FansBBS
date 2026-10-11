<script>
  import { renderMarkdown, highlightCode } from '../lib/markdown.js'

  let { source } = $props()

  let root
  const html = $derived(renderMarkdown(source))

  $effect(() => {
    html
    highlightCode(root)
  })
</script>

<div class="markdown" bind:this={root}>{@html html}</div>
