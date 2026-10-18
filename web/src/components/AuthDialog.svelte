<script>
  import Dialog from './Dialog.svelte'
  import { authDialog, login, register, requestPasswordReset } from '../lib/session.svelte.js'
  import { site } from '../lib/site.svelte.js'

  let fields = $state({ login: '', username: '', email: '', displayName: '', password: '' })
  let busy = $state(false)
  let error = $state('')

  const registering = $derived(authDialog.mode === 'register')
  // Asking for a password reset link.
  const forgot = $derived(authDialog.mode === 'forgot')
  // Shown once the link has been asked for.
  let sent = $state(false)
  // Registration needs an invite, and this visit came without one.
  const needsInvite = $derived(registering && site.registration === 'invite' && !authDialog.invite)

  $effect(() => {
    if (!authDialog.open) {
      fields.password = ''
      error = ''
      sent = false
      // Closing without logging in abandons what the visitor was doing.
      authDialog.then = null
    }
  })

  function switchMode(mode) {
    authDialog.mode = mode
    error = ''
    sent = false
  }

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      if (forgot) {
        await requestPasswordReset(fields.login.trim())
        sent = true
      } else if (registering) {
        await register({
          username: fields.username.trim(),
          email: fields.email.trim(),
          password: fields.password,
          display_name: fields.displayName.trim() || undefined,
          invite: authDialog.invite || undefined,
        })
      } else {
        await login(fields.login.trim(), fields.password)
      }
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<Dialog bind:open={authDialog.open} large title={forgot ? '找回密码' : registering ? '注册' : '登录'}>
  <form onsubmit={submit}>
    {#if forgot}
      {#if sent}
        <p class="sent" role="status">如果这个账号存在，重设密码的邮件已经发出，请查收邮箱（也看看垃圾邮件）。链接 1 小时内有效。</p>
      {:else}
        <p class="muted hint">输入用户名或邮箱，我们会寄去一个重设密码的链接。</p>
        <label class="field">
          <span>用户名或邮箱</span>
          <input class="input" bind:value={fields.login} required maxlength="254" autocomplete="username" autocapitalize="none" />
        </label>
      {/if}
    {:else if needsInvite}
      <p class="sent">本站目前只接受邀请注册。如果你有邀请链接，请直接打开它。</p>
    {:else if registering}
      {#if authDialog.invite}<p class="muted hint">你正在通过邀请链接注册。</p>{/if}
      <label class="field">
        <span>用户名</span>
        <input
          class="input"
          bind:value={fields.username}
          required
          pattern={'[A-Za-z0-9_\\-]{3,32}'}
          title="3–32 位字母、数字、下划线或连字符"
          autocomplete="username"
          autocapitalize="none"
        />
      </label>
      <label class="field">
        <span>邮箱</span>
        <input class="input" type="email" bind:value={fields.email} required maxlength="254" autocomplete="email" />
      </label>
      <label class="field">
        <span>昵称（可选，默认用用户名）</span>
        <input class="input" bind:value={fields.displayName} maxlength="64" autocomplete="nickname" />
      </label>
      <label class="field">
        <span>密码（至少 8 位）</span>
        <input
          class="input"
          type="password"
          bind:value={fields.password}
          required
          minlength="8"
          maxlength="72"
          autocomplete="new-password"
        />
      </label>
    {:else}
      <label class="field">
        <span>用户名或邮箱</span>
        <input class="input" bind:value={fields.login} required maxlength="254" autocomplete="username" autocapitalize="none" />
      </label>
      <label class="field">
        <span>密码</span>
        <input
          class="input"
          type="password"
          bind:value={fields.password}
          required
          maxlength="72"
          autocomplete="current-password"
        />
      </label>
    {/if}

    {#if error}
      <p class="error-text" role="alert">{error}</p>
    {/if}

    {#if !sent && !needsInvite}
      <button class="btn primary submit" disabled={busy}>
        {busy ? '请稍候…' : forgot ? '发送重设邮件' : registering ? '注册并登录' : '登录'}
      </button>
    {/if}
  </form>

  <p class="switch">
    {#if forgot}
      想起来了？<button type="button" onclick={() => switchMode('login')}>去登录</button>
    {:else if registering}
      已有账号？<button type="button" onclick={() => switchMode('login')}>去登录</button>
    {:else}
      还没有账号？<button type="button" onclick={() => switchMode('register')}>注册</button>
      <span class="sep">·</span>
      <button type="button" onclick={() => switchMode('forgot')}>忘记密码？</button>
    {/if}
  </p>
</Dialog>

<style>
  /* Larger than the other dialogs: on a phone it is the page signed in on,
     and inputs under 16px make iOS zoom in on them. */
  .field {
    margin-bottom: 16px;
  }

  .field > span {
    margin-bottom: 6px;
    font-size: 14px;
  }

  .input {
    height: 46px;
    padding: 0 14px;
    font-size: 16px;
  }

  .submit {
    width: 100%;
    height: 46px;
    margin-top: 8px;
    font-size: 16px;
    font-weight: 600;
  }

  .error-text {
    font-size: 14px;
  }

  .switch {
    margin-top: 18px;
    text-align: center;
    color: var(--muted);
    font-size: 14px;
  }

  .hint {
    margin-bottom: 14px;
    font-size: 14px;
  }

  .sent {
    margin: 4px 0 8px;
    font-size: 15px;
    line-height: 1.6;
  }

  .sep {
    margin: 0 8px;
  }

  .switch button {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
    text-decoration: underline;
  }
</style>
