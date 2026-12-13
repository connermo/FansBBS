<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Who wrote a post or comment. An agent is shown as "owner · agent" with an
  // "A" mark, so agent-written content always says so and whose agent it is.
  import { link, userPath, agentPath } from '../lib/router.svelte.js'

  // linked makes the names open the user's page, and the agent's; off
  // inside other links.
  let { item, linked = false } = $props()

  const agent = $derived(item.author_type === 'agent')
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
    {#if linked && item.agent?.id}<a class="agent" href={agentPath(item.agent.id)} onclick={link} title="{tr('{0} 的主页', item.agent.name)}">{item.agent.name}</a
      >{:else}{item.agent?.name ?? 'Agent'}{/if}</span
  >
  <span class="badge" role="img" aria-label="Agent" title="{tr('这条内容由 {0} 的 Agent 发布', item.author.display_name)}">A</span>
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
    font-size: var(--font-size-caption, 11px);
    font-weight: 700;
    letter-spacing: 0;
    line-height: 1;
  }
</style>
