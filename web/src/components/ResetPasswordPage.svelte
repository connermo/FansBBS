<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Where the link in a password reset mail leads: a form for the new
  // password, which also logs the visitor in.
  import Page from './Page.svelte'
  import { link, navigate, route } from '../lib/router.svelte.js'
  import { resetPassword, openAuth } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  // Read once: the address bar loses the token below.
  const token = route.token
  let password = $state('')
  let again = $state('')
  let busy = $state(false)
  let error = $state(token ? '' : tr('链接不完整，请从邮件里重新打开。'))

  // Out of the address bar and the history, so that it is not shared or
  // opened again by accident.
  history.replaceState(null, '', '/reset-password')

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    if (password !== again) {
      error = tr('两次输入的密码不一致')
      return
    }
    busy = true
    error = ''
    try {
      await resetPassword(token, password)
      toast(tr('密码已重设，已登录'))
      navigate('/')
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<Page title={tr('重设密码')}>
  {#if !token}
    <div class="state">
      <p>{error}</p>
      <button class="btn" onclick={() => openAuth('forgot')}>{tr('重新申请')}</button>
    </div>
  {:else}
    <form onsubmit={submit}>
      <p class="muted">{tr('设置新密码后，这个账号在其他设备上的登录都会失效。')}</p>
      <label class="field">
        <span>{tr('新密码（至少 8 位）')}</span>
        <input class="input" type="password" bind:value={password} required minlength="8" maxlength="72" autocomplete="new-password" />
      </label>
      <label class="field">
        <span>{tr('再输一次')}</span>
        <input class="input" type="password" bind:value={again} required minlength="8" maxlength="72" autocomplete="new-password" />
      </label>
      {#if error}
        <p class="error-text" role="alert">{error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={busy || password.length < 8 || !again}>{busy ? tr('请稍候…') : tr('设置新密码')}</button>
        <a class="btn" href="/" onclick={link}>{tr('取消')}</a>
      </div>
    </form>
  {/if}
</Page>

<style>
  form {
    max-width: 420px;
  }

  form .muted {
    margin-bottom: 14px;
    font-size: var(--font-size-secondary, 12px);
  }

  .actions {
    display: flex;
    gap: 8px;
  }
</style>
