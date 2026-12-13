<script>
  import { tr } from '../lib/i18n.svelte.js'
  import UserRound from '@lucide/svelte/icons/user-round'
  import Clock3 from '@lucide/svelte/icons/clock-3'
  import { todoLabels, todoAssignees } from '../lib/todos.svelte.js'
  import Avatar from './Avatar.svelte'
  let { todo } = $props()
  const members = $derived(todoAssignees(todo).filter((u) => u.accepted))
</script>

<span class="todo-picture">
{#if members.length}
  <span class="claimed" class:group={members.length > 1} title={tr('接单人：{0}', members.map((u) => u.display_name || u.username).join('、'))}>
    {#each members.slice(0,2) as member (member.id)}<span class="member"><Avatar user={member} size={members.length > 1 ? 28 : 40} /></span>{/each}
    {#if members.length > 2}<span class="more">+{members.length - 2}</span>{/if}
  </span>
{:else}
  <span class="unclaimed" role="img" aria-label={todo.status === 'pending' ? tr('等待接单') : todo.status === 'cancelled' ? tr('已取消') : tr('未接单')} title={todo.status === 'pending' ? tr('等待接单') : todo.status === 'cancelled' ? tr('已取消') : tr('未接单')}>
    <UserRound size={21} strokeWidth={1.6} />
    <span class="clock"><Clock3 size={12} strokeWidth={1.8} /></span>
  </span>
{/if}
 <span class="status-dot {todo.status}" role="img" aria-label={todoLabels[todo.status]} title={todoLabels[todo.status]}></span>
</span>

<style>
 .todo-picture { position:relative; display:inline-flex; flex:none; width:40px; height:40px; }
 .status-dot { position:absolute; top:50%; left:-16px; transform:translateY(-50%); width:8px; height:8px; border-radius:50%; pointer-events:auto; background:var(--muted); }
 .status-dot.active { background:#3b82f6; } .status-dot.review { background:#d7a044; } .status-dot.done { background:#22a06b; } .status-dot.rejected { background:var(--danger); } .status-dot.cancelled { background:var(--border-hover); }
 .claimed,.unclaimed { display:inline-flex; flex:none; width:40px; height:40px; align-items:center; justify-content:center; }
 .group { position:relative; } .group .member { position:absolute; top:0; left:0; border-radius:50%; box-shadow:0 0 0 2px var(--bg); } .group .member:nth-child(2) { top:auto; left:auto; bottom:0; right:0; }
 .more { position:absolute; right:-5px; bottom:-3px; background:var(--bg-side); color:var(--muted); border:1px solid var(--border); border-radius:8px; padding:0 3px; font-size:9px; line-height:14px; }
 .unclaimed { position:relative; border:1px dashed var(--border-hover); border-radius:50%; background:var(--tint); color:var(--muted); box-sizing:border-box; }
 .clock { position:absolute; bottom:-2px; right:-2px; display:grid; place-items:center; width:18px; height:18px; border:2px solid var(--bg); border-radius:50%; background:var(--bg-side); color:var(--muted); }
</style>
