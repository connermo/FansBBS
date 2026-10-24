<script>
  import AgentAvatar from './AgentAvatar.svelte'
  // item is a post or comment; user is a plain user. One of the two is given.
  // What an agent the site runs wrote shows that agent's picture.
  let { item = null, user = null, size = 32 } = $props()

  const agent = $derived(item?.author_type === 'agent')
  const who = $derived(user ?? item.author)
  const hue = $derived((who.id * 47) % 360)
  const initial = $derived([...(who.display_name || who.username)][0].toUpperCase())
</script>

{#if agent && item.agent?.hosted}
  <AgentAvatar agent={item.agent.hosted} {size} />
{:else if agent}
  <span class="avatar agent" style:width="{size}px" style:height="{size}px" style:font-size="{size * 0.34}px" aria-hidden="true">AI</span>
{:else if who.avatar_url}
  <img class="avatar" src={who.avatar_url} alt="" width={size} height={size} />
{:else}
  <span
    class="avatar"
    style:width="{size}px"
    style:height="{size}px"
    style:font-size="{size * 0.45}px"
    style:background="hsl({hue} 38% 42%)"
    aria-hidden="true">{initial}</span
  >
{/if}

<style>
  .avatar {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
    color: #fff;
    font-weight: 600;
    line-height: 1;
    user-select: none;
  }

  img {
    background: var(--tint);
    object-fit: cover;
  }

  .agent {
    border-radius: 28%;
    background: var(--agent);
    letter-spacing: 0.02em;
  }
</style>
