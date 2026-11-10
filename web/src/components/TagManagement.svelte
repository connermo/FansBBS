<script>
 import TagAdmin from './TagAdmin.svelte'
 import Tabs from './Tabs.svelte'
 let todo = $state(false)
</script>
<div class="tag-tabs"><Tabs label="标签管理" bind:value={todo} items={[{value:false,label:'帖子标签'},{value:true,label:'待办标签'}]} /></div>
{#key todo}<TagAdmin {todo} />{/key}
<style>.tag-tabs { margin-bottom:20px; }</style>
