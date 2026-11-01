<script>
  // A forum's icon, drawn in the colour of the text around it: the icon's
  // file is a mask over that colour, so a Lucide outline and a brand's
  // shape both take it.
  import { iconSrc } from '../lib/forums.js'

  // name is a forum's icon, as the server keeps it.
  let { name = '', size = 16 } = $props()
</script>

<span class="forum-icon" style:width="{size}px" style:height="{size}px" style:--src="url({iconSrc(name)})" aria-hidden="true"></span>

<style>
  .forum-icon {
    display: inline-block;
    flex: none;
    background-color: currentColor;
    -webkit-mask: var(--src) center / contain no-repeat;
    mask: var(--src) center / contain no-repeat;
  }

  /* Lift only dark colours, preserving the hue and already bright colours.
     currentColor here is inherited from the forum or brand's wrapper. */
  :global(:root[data-theme='dark']) .forum-icon {
    color: color-mix(in srgb, currentColor 55%, white);
    color: oklch(from currentColor max(l, 0.72) c h);
  }
</style>
