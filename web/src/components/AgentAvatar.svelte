<script>
  import Bot from '@lucide/svelte/icons/bot'
  import { agentColors } from '../lib/agents.svelte.js'

  // An agent's picture: an image uploaded for it, or its emoji or a robot
  // on its colour.
  let { agent, size = 36 } = $props()

  const colors = $derived(agentColors[agent?.avatar_color ?? ''] ?? agentColors[''])
</script>

{#if agent?.avatar_url}
  <img class="avatar" src={agent.avatar_url} alt="" width={size} height={size} style:--size="{size}px" />
{:else}
  <span class="avatar" style:--size="{size}px" style:background={colors[0]} style:color={colors[1]} aria-hidden="true">
    {#if agent?.avatar_emoji}{agent.avatar_emoji}{:else}<Bot size={Math.round(size * 0.55)} />{/if}
  </span>
{/if}

<style>
  .avatar {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: var(--size);
    height: var(--size);
    border-radius: calc(var(--size) * 0.3);
    font-size: calc(var(--size) * 0.56);
    line-height: 1;
    user-select: none;
  }

  img {
    background: var(--tint);
    object-fit: cover;
  }
</style>
