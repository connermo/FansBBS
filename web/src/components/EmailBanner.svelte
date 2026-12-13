<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Across the top while the visitor's address is not confirmed: until it is
  // they can read but not write.
  import MailWarning from '@lucide/svelte/icons/mail-warning'
  import { link } from '../lib/router.svelte.js'
  import { session, resendVerification } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let busy = $state(false)

  async function resend() {
    busy = true
    try {
      await resendVerification()
      toast(tr('验证邮件已发送'))
    } catch (err) {
      toast(err.message)
    } finally {
      busy = false
    }
  }
</script>

<div class="banner" role="status">
  <MailWarning size={16} />
  <span class="text">{tr('验证邮件已发送到')} <b>{session.user.email}</b>{tr('，打开邮件里的链接后才能发帖、回复和点赞。')}</span>
  <button class="btn plain small" disabled={busy} onclick={resend}>{busy ? tr('发送中…') : tr('重新发送')}</button>
  <a class="btn plain small" href="/settings/profile" onclick={link}>{tr('更改邮箱')}</a>
</div>

<style>
  .banner {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    min-height: 38px;
    padding: 4px 12px 4px 16px;
    border-bottom: 1px solid var(--warning-border);
    background: var(--warning-soft);
    color: var(--warning);
    font-size: var(--font-size-secondary, 12px);
  }

  .banner > :global(svg) {
    flex: none;
  }

  .text {
    flex: 1;
    min-width: 0;
  }

  b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .btn {
    flex: none;
    color: inherit;
  }
</style>
