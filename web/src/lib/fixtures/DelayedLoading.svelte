<script>
  import { delayedLoading } from '../delayedLoading.svelte.js'
  let { pending = false, requestKey = 0 } = $props()
  const indicator = delayedLoading(() => pending, () => requestKey)
</script>
{#if indicator.visible}<p role="status">加载中</p>{/if}
