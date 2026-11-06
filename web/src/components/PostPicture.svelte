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
<span class="post-picture">
{#if thumbnail && failed !== thumbnail}
  <img class="preview" src={thumbnail} alt="" width="40" height="40" loading="lazy" decoding="async" referrerpolicy="no-referrer" onerror={() => failed = thumbnail} />
{:else}
  <Avatar item={post} size={40} />
{/if}
{#if post.viewer?.unread}
  <span class="unread-dot" role="img" aria-label="未读" title="未读帖子或有新回复"></span>
{/if}
</span>
<style>
  .post-picture { position: relative; display: inline-flex; flex: none; width: 40px; height: 40px; }
  .unread-dot { position: absolute; top: -2px; right: -2px; width: 12px; height: 12px; border: 2px solid var(--bg); border-radius: 50%; background: var(--unread-indicator); pointer-events: none; }
  .preview { width:40px; height:40px; flex:none; object-fit:cover; object-position:center; border-radius:9px; background:var(--tint); }
</style>
