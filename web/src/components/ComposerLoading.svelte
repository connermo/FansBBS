<script>
  import { tr } from '../lib/i18n.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'

  let { failed = false, onclose } = $props()
  const loading = delayedLoading(() => !failed)
</script>

<section class="pane composer-loading" aria-label={tr('发帖')} aria-busy={!failed}>
  <header>
    <button class="icon-btn" type="button" aria-label={tr('取消')} title={tr('关闭发帖')} onclick={onclose}><X size={20} /></button>
    <span>{tr('发帖')}</span>
  </header>
  <div class="content">
    {#if failed}
      <div role="alert">
        <p>{tr('编辑器没能加载，可能是网络中断或站点刚刚更新。已保存的草稿仍在本机。')}</p>
        <button class="btn primary" type="button" onclick={() => location.reload()}>{tr('刷新重试')}</button>
      </div>
    {:else if loading.visible}
      <div role="status" aria-label={tr('正在打开编辑器')}>
        <span class="skeleton title"></span>
        <span class="skeleton tools"></span>
        {#each [100, 92, 72] as width}<span class="skeleton line" style:width="{width}%"></span>{/each}
      </div>
    {/if}
  </div>
</section>

<style>
  .pane { display: flex; flex-direction: column; min-width: 0; min-height: 0; background: var(--bg); }
  header { display: flex; flex: none; align-items: center; gap: 10px; height: 56px; padding: 0 12px; border-bottom: 1px solid var(--border); color: var(--muted); }
  .content { width: 100%; max-width: 740px; margin: 0 auto; padding: 24px 40px; }
  .skeleton { display: block; }
  .title { width: 45%; height: 28px; margin-bottom: 24px; }
  .tools { width: 100%; height: 32px; margin-bottom: 28px; }
  .line { height: 15px; margin-bottom: 16px; }
  p { margin-bottom: 16px; }
  @media (max-width: 767px) { .content { padding: 24px 20px; } }
</style>
