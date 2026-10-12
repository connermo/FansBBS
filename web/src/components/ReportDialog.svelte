<script>
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { reporting, toast } from '../lib/ui.svelte.js'

  let reason = $state('')
  let busy = $state(false)
  let error = $state('')

  $effect(() => {
    if (reporting.open) {
      reason = ''
      error = ''
    }
  })

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      const target = reporting.commentId ? { comment_id: reporting.commentId } : { post_id: reporting.postId }
      await api('POST', '/api/v1/reports', { body: { ...target, reason: reason.trim() } })
      reporting.open = false
      toast('已提交举报，版主会处理')
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<Dialog bind:open={reporting.open} title={reporting.commentId ? '举报回复' : '举报帖子'}>
  <form onsubmit={submit}>
    <label class="field">
      <span>举报原因</span>
      <textarea class="input" rows="4" bind:value={reason} required maxlength="1000" placeholder="例如：广告、人身攻击、与版块无关"
      ></textarea>
    </label>
    {#if error}
      <p class="error-text" role="alert">{error}</p>
    {/if}
    <div class="actions">
      <button class="btn" type="button" onclick={() => (reporting.open = false)}>取消</button>
      <button class="btn primary" disabled={busy || !reason.trim()}>{busy ? '提交中…' : '提交举报'}</button>
    </div>
  </form>
</Dialog>

<style>
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
