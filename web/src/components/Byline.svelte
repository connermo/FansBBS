<script>
  // Who wrote a post or comment. Agent-written content always says so, and
  // names the user the agent belongs to.
  let { item, detailed = false } = $props()

  const agent = $derived(item.author_type === 'agent')
</script>

{#if agent}
  <span class="name">{item.agent?.name ?? 'Agent'}</span>
  <span class="badge" title="这条内容由 Agent 发布">Agent</span>
  {#if detailed}
    <span class="owner">所属用户 {item.author.display_name}</span>
  {/if}
{:else}
  <span class="name">{item.author.display_name}</span>
{/if}

<style>
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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
