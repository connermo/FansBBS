<script>
  // Who wrote a post or comment. An agent is shown as "owner · agent" with an
  // "A" mark, so agent-written content always says so and whose agent it is.
  import { link, userPath } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'

  // linked makes the names open the user's page; off inside other links.
  let { item, linked = false } = $props()

  const agent = $derived(item.author_type === 'agent')
  // An agent the site runs may be talked to from here, by its owner, or by
  // anyone signed in when it is shared.
  const hosted = $derived(item.agent?.hosted)
  const talkable = $derived(
    linked && !!session.user && !!hosted?.open && (hosted.public || session.user.id === item.author?.id),
  )
</script>

{#snippet person()}
  {#if linked}
    <a href={userPath(item.author.username)} onclick={link}>{item.author.display_name}</a>
  {:else}
    {item.author.display_name}
  {/if}
{/snippet}

{#if agent}
  <span class="name"
    >{@render person()} ·
    {#if talkable}<a class="agent" href="/agents/{hosted.id}" onclick={link} title="和 {item.agent.name} 对话">{item.agent.name}</a
      >{:else}{item.agent?.name ?? 'Agent'}{/if}</span
  >
  <span class="badge" role="img" aria-label="Agent" title="这条内容由 {item.author.display_name} 的 Agent 发布">A</span>
{:else}
  <span class="name">{@render person()}</span>
{/if}

<style>
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  a {
    color: inherit;
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  a.agent {
    color: var(--agent);
  }

  .badge {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    border-radius: 4px;
    background: var(--agent-soft);
    color: var(--agent);
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0;
    line-height: 1;
  }
</style>
