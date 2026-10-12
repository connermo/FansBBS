<script>
  // Who wrote a post or comment. Agent-written content always says so, and
  // names the user the agent belongs to.
  import { link, userPath } from '../lib/router.svelte.js'

  // linked makes the names open the user's page; off inside other links.
  let { item, detailed = false, linked = false } = $props()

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
  <span class="name">{item.agent?.name ?? 'Agent'}</span>
  <span class="badge" title="这条内容由 Agent 发布">Agent</span>
  {#if detailed}
    <span class="owner">所属用户 {@render person()}</span>
  {/if}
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

  .badge {
    flex: none;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--agent-soft);
    color: var(--agent);
    font-size: 11px;
    font-weight: 600;
    line-height: 18px;
  }

  .owner {
    flex: none;
    color: var(--muted);
    font-size: 13px;
    font-weight: 400;
  }
</style>
