<script>
  import Avatar from './Avatar.svelte'
  let { post } = $props()
  let failed = $state('')
</script>
{#if post.preview_image && failed !== post.preview_image}
  <img class="preview" src={post.preview_image} alt="" width="40" height="40" loading="lazy" decoding="async" referrerpolicy="no-referrer" onerror={() => failed = post.preview_image} />
{:else}
  <Avatar item={post} size={40} />
{/if}
<style>
  .preview { width:40px; height:40px; flex:none; object-fit:cover; object-position:center; border-radius:9px; background:var(--tint); }
</style>
