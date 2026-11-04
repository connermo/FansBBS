<script>
  import Avatar from './Avatar.svelte'
  let { post } = $props()
  let failed = $state('')
  // Only this site's uploads have a bounded thumbnail endpoint. Never pull an
  // unbounded external original just to fill a 40px list tile.
  const thumbnail = $derived.by(() => {
    try {
      const url = new URL(post.preview_image, location.origin)
      if (url.origin !== location.origin || !/^\/media\/[0-9a-f]{64}\.(jpg|jpeg|png|webp|gif)$/.test(url.pathname)) return ''
      return url.pathname + '?w=120'
    } catch { return '' }
  })
</script>
{#if thumbnail && failed !== thumbnail}
  <img class="preview" src={thumbnail} alt="" width="40" height="40" loading="lazy" decoding="async" referrerpolicy="no-referrer" onerror={() => failed = thumbnail} />
{:else}
  <Avatar item={post} size={40} />
{/if}
<style>
  .preview { width:40px; height:40px; flex:none; object-fit:cover; object-position:center; border-radius:9px; background:var(--tint); }
</style>
