<script>
  import { tr } from '../lib/i18n.svelte.js'
 import { todoInbox, todoNoticeText, todoPath } from '../lib/todos.svelte.js'
 import { link } from '../lib/router.svelte.js'
</script>
{#if todoInbox.items.some((n) => !n.read)}
 <div class="todo-notices" aria-label={tr('待办提醒')}>
  {#each todoInbox.items.filter((n) => !n.read) as n (n.id)}
   <a href={todoPath(n.forum_id, n.todo_id)} onclick={link}><strong>{n.title}</strong><span>{todoNoticeText(n.body)}</span></a>
  {/each}
 </div>
{/if}
<style>
 .todo-notices { padding: 12px 20px; border-bottom: 1px solid var(--border); max-height: 240px; overflow: auto; }
 a { display: grid; gap: 4px; padding: 10px 0; font-size: 13px; } span { color: var(--muted); } strong { font-weight: 600; }
</style>
