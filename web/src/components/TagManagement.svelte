<script>
  import { tr } from '../lib/i18n.svelte.js'
 import TagAdmin from './TagAdmin.svelte'
 import Tabs from './Tabs.svelte'
 let todo = $state(false)
</script>
<div class="tag-tabs"><Tabs label={tr('标签管理')} bind:value={todo} items={[{value:false,label:tr('帖子标签')},{value:true,label:tr('待办标签')}]} /></div>
{#key todo}<TagAdmin {todo} />{/key}
<style>.tag-tabs { margin-bottom:20px; }</style>
