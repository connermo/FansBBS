<script>
 import TagAdmin from './TagAdmin.svelte'
 let todo = $state(false)
</script>
<div class="tabs" role="tablist" aria-label="标签管理">
 <button type="button" class:active={!todo} role="tab" aria-selected={!todo} onclick={() => todo = false}>帖子标签</button>
 <button type="button" class:active={todo} role="tab" aria-selected={todo} onclick={() => todo = true}>待办标签</button>
</div>
{#key todo}<TagAdmin {todo} />{/key}
<style>
 .tabs { display:flex; gap:16px; margin-bottom:20px; border-bottom:1px solid var(--border); }
 .tabs button { appearance:none; display:inline-flex; align-items:center; justify-content:center; padding:10px 0; margin-bottom:-1px; border:0; border-bottom:2px solid transparent; border-radius:0; background:transparent; color:var(--muted); font:inherit; line-height:24px; cursor:pointer; }
 .tabs button:hover { color:var(--text); }
 .tabs button:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
 .tabs button.active { color:var(--text); border-bottom-color:var(--accent); font-weight:600; }
</style>
