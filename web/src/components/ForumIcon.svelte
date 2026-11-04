<script>
  // A forum's icon, drawn in the colour of the text around it: the icon's
  // file is a mask over that colour, so a Lucide outline and a brand's
  // shape both take it.
  import Megaphone from '@lucide/svelte/icons/megaphone'
  import Cpu from '@lucide/svelte/icons/cpu'
  import Terminal from '@lucide/svelte/icons/terminal'
  import FlaskConical from '@lucide/svelte/icons/flask-conical'
  import GitBranch from '@lucide/svelte/icons/git-branch'
  import Users from '@lucide/svelte/icons/users'
  const inlineIcons = { megaphone: Megaphone, cpu: Cpu, terminal: Terminal, 'flask-conical': FlaskConical, 'git-branch': GitBranch, users: Users }
  import { iconSrc } from '../lib/forums.js'

  // name is a forum's icon, as the server keeps it.
  let { name = '', size = 16 } = $props()
</script>

{#if inlineIcons[name]}
  {@const Icon = inlineIcons[name]}
  <span class="inline-icon" aria-hidden="true"><Icon {size} /></span>
{:else}
<span class="forum-icon" style:width="{size}px" style:height="{size}px" style:--src="url({iconSrc(name)})" aria-hidden="true"></span>
{/if}

<style>
  .inline-icon { display: inline-flex; flex: none; }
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
