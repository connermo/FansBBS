<script>
 import Field from '../Field.svelte'
 let {error = ''} = $props()
</script>
<Field label="名称" hint="请输入名称" {error} required>
 {#snippet children(attributes)}<input {...attributes} required />{/snippet}
</Field>
