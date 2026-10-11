<script>
  import Dialog from './Dialog.svelte'
  import { authDialog, login, register } from '../lib/session.svelte.js'

  let fields = $state({ login: '', username: '', email: '', displayName: '', password: '' })
  let busy = $state(false)
  let error = $state('')

  const registering = $derived(authDialog.mode === 'register')

  $effect(() => {
    if (!authDialog.open) {
      fields.password = ''
      error = ''
      // Closing without logging in abandons what the visitor was doing.
      authDialog.then = null
    }
  })

  function switchMode(mode) {
    authDialog.mode = mode
    error = ''
  }

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      if (registering) {
        await register({
          username: fields.username.trim(),
          email: fields.email.trim(),
          password: fields.password,
          display_name: fields.displayName.trim() || undefined,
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

<Dialog bind:open={authDialog.open} title={registering ? '注册' : '登录'}>
  <form onsubmit={submit}>
    {#if registering}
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

    <button class="btn primary submit" disabled={busy}>
      {busy ? '请稍候…' : registering ? '注册并登录' : '登录'}
    </button>
  </form>

  <p class="switch">
    {#if registering}
      已有账号？<button type="button" onclick={() => switchMode('login')}>去登录</button>
    {:else}
      还没有账号？<button type="button" onclick={() => switchMode('register')}>注册</button>
    {/if}
  </p>
</Dialog>

<style>
  .submit {
    width: 100%;
    margin-top: 8px;
  }

  .switch {
    margin-top: 14px;
    text-align: center;
    color: var(--muted);
    font-size: 13px;
  }

  .switch button {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    cursor: pointer;
    text-decoration: underline;
  }
</style>
