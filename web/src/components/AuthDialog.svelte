<script>
  import LanguageSelect from './LanguageSelect.svelte'
  import { tr } from '../lib/i18n.svelte.js'
  import { untrack } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { solve } from '../lib/pow.js'
  import { authDialog, login, register, requestPasswordReset } from '../lib/session.svelte.js'
  import { site } from '../lib/site.svelte.js'

  let { inline = false } = $props()

  // trap is a field people do not see: a script filling in every field
  // fills it in too, and the server turns the registration away.
  let fields = $state({ login: '', username: '', email: '', displayName: '', password: '', trap: '' })
  let busy = $state(false)
  let error = $state('')

  const setup = $derived(Boolean(site.needs_setup))
  const registering = $derived(setup || authDialog.mode === 'register')
  // Asking for a password reset link.
  const forgot = $derived(!setup && authDialog.mode === 'forgot')
  // Shown once the link has been asked for.
  let sent = $state(false)
  // Registration needs an invite, and this visit came without one.
  const needsInvite = $derived(!setup && registering && site.registration === 'invite' && !authDialog.invite)

  $effect(() => {
    if (!inline && !authDialog.open) {
      fields.password = ''
      error = ''
      sent = false
      // Closing without logging in abandons what the visitor was doing.
      authDialog.then = null
    }
  })

  // Registering takes the server's challenge solved, which is worked out
  // while the form is being filled in, and not too soon after it was given.
  let proof = null
  function prepareProof() {
    proof?.stop.abort()
    const stop = new AbortController()
    const asked = Date.now()
    const pending = api('POST', '/api/v1/auth/challenge').then(async (c) => ({
      challenge: c.challenge,
      readyAt: asked + c.wait_seconds * 1000 + 300,
      solution: await solve(c.challenge, c.bits, stop.signal),
    }))
    pending.catch(() => {})
    proof = { stop, pending }
  }

  $effect(() => {
    const wanted = (inline || authDialog.open) && registering && !needsInvite
    untrack(() => {
      if (wanted && !proof) prepareProof()
      else if (!wanted && proof) {
        proof.stop.abort()
        proof = null
      }
    })
    return () => { proof?.stop.abort(); proof = null }
  })

  async function solved() {
    let done
    try {
      done = await proof.pending
    } catch {
      prepareProof()
      throw new Error(tr('人机验证没有完成，请再试一次'))
    }
    const wait = done.readyAt - Date.now()
    if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait))
    return done
  }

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
        const { challenge, solution } = await solved()
        await register({
          username: fields.username.trim(),
          email: fields.email.trim(),
          password: fields.password,
          display_name: fields.displayName.trim() || undefined,
          invite: authDialog.invite || undefined,
          challenge,
          solution,
          website: fields.trap || undefined,
        })
      } else {
        await login(fields.login.trim(), fields.password)
      }
    } catch (err) {
      error = err.message
      // A challenge refused or spent is no use for another try.
      if (['invalid_challenge', 'challenge_expired', 'challenge_required'].includes(err.code)) prepareProof()
    } finally {
      busy = false
    }
  }
</script>

{#snippet authContent()}
  {#if inline}
    <div class="inline-heading">
      <div class="auth-toolbar">
        <p>{setup ? 'GET STARTED' : 'WELCOME BACK'}</p>
        <div class="language"><LanguageSelect showLabel /></div>
      </div>
      <h1>{setup ? tr('创建账号') : forgot ? tr('找回密码') : registering ? tr('创建账号') : tr('登录账号')}</h1>
      <span>{setup ? tr('填写下面的信息，开启你的 FansBBS 社区。') : forgot ? tr('输入账号信息以重设密码。') : registering ? tr('加入这里，开始交流。') : tr('欢迎回来，请输入账号信息。')}</span>
    </div>
  {:else}
  <div class="auth-intro">
    <div class="auth-mark" aria-hidden="true"><span></span><span></span><span></span></div>
    <div class="auth-kicker">{site.name || 'FansBBS'} <span> / COMMUNITY</span></div>
    <h1>{setup ? tr('欢迎使用 FansBBS。') : forgot ? tr('找回你的账号。') : registering ? tr('加入对话。') : tr('欢迎回来。')}</h1>
    <p>{setup ? tr('填写下面的信息，开启你的社区。') : forgot ? tr('我们会帮你重新连接到这里。') : registering ? tr('从一次交流开始，发现更多可能。') : tr('好想法，值得继续交流。')}</p>
  </div>
  {/if}
  <form onsubmit={submit}>
    {#if forgot}
      {#if sent}
        <p class="sent" role="status">{tr('如果这个账号存在，重设密码的邮件已经发出，请查收邮箱（也看看垃圾邮件）。链接 1 小时内有效。')}</p>
      {:else}
        <p class="muted hint">{tr('输入用户名或邮箱，我们会寄去一个重设密码的链接。')}</p>
        <label class="field">
          <span>{tr('用户名或邮箱')}</span>
          <input class="input" bind:value={fields.login} required maxlength="254" autocomplete="username" autocapitalize="none" />
        </label>
      {/if}
    {:else if needsInvite}
      <p class="sent">{tr('本站目前只接受邀请注册。如果你有邀请链接，请直接打开它。')}</p>
    {:else if registering}
      {#if authDialog.invite}<p class="muted hint">{tr('你正在通过邀请链接注册。')}</p>{/if}
      {#if site.terms_url || site.privacy_url}
        <p class="muted hint">
          {tr('注册即表示你同意本站的')}{#if site.terms_url}<a href={site.terms_url} target="_blank" rel="noopener">{tr('服务条款')}</a>{/if}{#if site.terms_url && site.privacy_url}{tr('和')}{/if}{#if site.privacy_url}<a href={site.privacy_url} target="_blank" rel="noopener">{tr('隐私政策')}</a>{/if}。
        </p>
      {/if}
      <label class="field">
        <span>{tr('用户名')}</span>
        <input
          class="input"
          bind:value={fields.username}
          required
          pattern={'[A-Za-z0-9_\\-]{3,32}'}
          title={tr('3–32 位字母、数字、下划线或连字符')}
          autocomplete="username"
          autocapitalize="none"
        />
      </label>
      <label class="field">
        <span>{tr('邮箱')}</span>
        <input class="input" type="email" bind:value={fields.email} required maxlength="254" autocomplete="email" />
      </label>
      <label class="field">
        <span>{tr('昵称（可选，默认用用户名）')}</span>
        <input class="input" bind:value={fields.displayName} maxlength="64" autocomplete="nickname" />
      </label>
      <label class="trap" aria-hidden="true">
        <span>{tr('留空')}</span>
        <input tabindex="-1" bind:value={fields.trap} autocomplete="off" name="leave_empty" />
      </label>
      <label class="field">
        <span>{tr('密码（至少 8 位）')}</span>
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
        <span>{tr('用户名或邮箱')}</span>
        <input class="input" bind:value={fields.login} required maxlength="254" autocomplete="username" autocapitalize="none" />
      </label>
      <label class="field">
        <span>{tr('密码')}</span>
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
        {busy ? tr('请稍候…') : forgot ? tr('发送重设邮件') : setup ? tr('注册并成为管理员') : registering ? tr('注册并登录') : tr('登录')}
      </button>
    {/if}
  </form>

  {#if !setup}
  <p class="switch">
    {#if forgot}
      {tr('想起来了？')}<button type="button" onclick={() => switchMode('login')}>{tr('去登录')}</button>
    {:else if registering}
      {tr('已有账号？')}<button type="button" onclick={() => switchMode('login')}>{tr('去登录')}</button>
    {:else}
      {tr('还没有账号？')}<button type="button" onclick={() => switchMode('register')}>{tr('注册')}</button>
      <span class="sep">·</span>
      <button type="button" onclick={() => switchMode('forgot')}>{tr('忘记密码？')}</button>
    {/if}
  </p>
  {/if}
{/snippet}

{#if inline}
  <div class="inline-auth">{@render authContent()}</div>
{:else}
  <Dialog bind:open={authDialog.open} large title={forgot ? tr('找回密码') : registering ? tr('注册') : tr('登录')}>
    {@render authContent()}
  </Dialog>
{/if}

<style>
  .inline-auth { width: 100%; max-width: 360px; }
  .inline-heading { margin-bottom: 32px; }
  .auth-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; margin-bottom: 12px; }
  .language { font-size: var(--font-size-body, 14px); }
  .inline-heading p { margin: 0; color: #63806e; font-size: var(--font-size-caption, 11px); font-weight: 700; letter-spacing: .16em; }
  .inline-heading h1 { margin: 0 0 8px; color: var(--text); font-size: 30px; letter-spacing: -.03em; }
  .inline-heading span { color: var(--muted); font-size: var(--font-size-body, 14px); }
  .auth-intro {
    position: relative;
    overflow: hidden;
    margin: -4px 0 24px;
    padding: 24px;
    border-radius: 12px;
    color: #f7f5ee;
    background: radial-gradient(circle at 88% 15%, #436c5e 0, transparent 38%), linear-gradient(135deg, #172c2a, #213f37 70%, #314c3c);
  }

  .auth-intro::after {
    content: '';
    position: absolute;
    right: -22px;
    bottom: -78px;
    width: 180px;
    height: 180px;
    border: 1px solid rgb(220 244 218 / 20%);
    border-radius: 50%;
    box-shadow: 0 0 0 24px rgb(220 244 218 / 5%), 0 0 0 48px rgb(220 244 218 / 4%);
    pointer-events: none;
  }

  .auth-mark { display: flex; gap: 4px; margin-bottom: 22px; }
  .auth-mark span { width: 7px; height: 7px; border-radius: 50%; background: #c4de9d; }
  .auth-mark span:nth-child(2) { opacity: .65; }
  .auth-mark span:nth-child(3) { opacity: .35; }
  .auth-kicker { position: relative; z-index: 1; font-size: var(--font-size-caption, 11px); font-weight: 700; letter-spacing: .12em; }
  .auth-kicker span { color: #b4ccad; font-weight: 500; }
  .auth-intro h1 { position: relative; z-index: 1; margin: 12px 0 5px; font-size: 28px; line-height: 1.25; letter-spacing: -.04em; }
  .auth-intro p { position: relative; z-index: 1; margin: 0; color: #d3e0d2; font-size: var(--font-size-body, 14px); }

  /* Larger than the other dialogs: on a phone it is the page signed in on,
     and inputs under 16px make iOS zoom in on them. */
  .field {
    margin-bottom: 16px;
  }

  .field > span {
    margin-bottom: 6px;
    font-size: var(--font-size-body, 14px);
  }

  .input {
    height: 46px;
    padding: 0 14px;
    font-size: var(--font-size-input, 16px);
    border-radius: 9px;
  }

  /* Out of sight and out of reach, but in the form for a script to find. */
  .trap {
    position: absolute;
    left: -10000px;
    width: 1px;
    height: 1px;
    overflow: hidden;
  }

  .submit {
    width: 100%;
    height: 46px;
    margin-top: 8px;
    font-size: var(--font-size-body, 16px);
    font-weight: 600;
    border-radius: 9px;
  }

  .error-text {
    font-size: var(--font-size-body, 14px);
  }

  .switch {
    margin-top: 18px;
    text-align: center;
    color: var(--muted);
    font-size: var(--font-size-body, 14px);
  }

  .hint {
    margin-bottom: 14px;
    font-size: var(--font-size-secondary, 14px);
  }

  .sent {
    margin: 4px 0 8px;
    font-size: var(--font-size-body, 15px);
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
