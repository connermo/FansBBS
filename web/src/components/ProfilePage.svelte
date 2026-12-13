<script>
  import LanguageSelect from './LanguageSelect.svelte'
  import { tr } from '../lib/i18n.svelte.js'
  import Avatar from './Avatar.svelte'
  import AvatarPicker from './AvatarPicker.svelte'
  import Dialog from './Dialog.svelte'
  import Page from './Page.svelte'
  import { api, uploadImage } from '../lib/api.js'
  import { link, navigate, userPath } from '../lib/router.svelte.js'
  import { session, openAuth, updateUser, changeEmail, resendVerification, changePassword, changeUsername, logoutEverywhere, closeAccount } from '../lib/session.svelte.js'
  import { site } from '../lib/site.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let form = $state({ displayName: '', bio: '', website: '', github: '', location: '' })
  let busy = $state(false)
  let error = $state('')

  $effect(() => {
    if (session.user) {
      const u = session.user
      form = { displayName: u.display_name, bio: u.bio ?? '', website: u.website ?? '', github: u.github ?? '', location: u.location ?? '' }
    }
  })

  let picker = $state()
  let avatarBusy = $state(false)
  let avatarOpen = $state(new URLSearchParams(location.search).get('avatar') === 'choose')

  async function savePresetAvatar(file) {
    avatarBusy = true
    try {
      await setAvatar((await uploadImage(file)).path)
      toast(tr('头像已更新'))
    } finally { avatarBusy = false }
  }

  // The picture is saved at once, apart from the rest of the form.
  async function setAvatar(path) {
    updateUser(await api('PATCH', '/api/v1/me', { body: { avatar_url: path } }))
  }

  async function pickAvatar(event) {
    const file = event.currentTarget.files[0]
    event.currentTarget.value = ''
    if (!file) return
    avatarBusy = true
    error = ''
    try {
      await setAvatar((await uploadImage(file)).path)
      toast(tr('头像已更新'))
    } catch (err) {
      error = err.message
    } finally {
      avatarBusy = false
    }
  }

  async function clearAvatar() {
    avatarBusy = true
    error = ''
    try {
      await setAvatar('')
      toast(tr('已恢复默认头像'))
    } catch (err) {
      error = err.message
    } finally {
      avatarBusy = false
    }
  }

  let mail = $state({ email: '', password: '', busy: false, error: '' })

  async function saveEmail(event) {
    event.preventDefault()
    if (mail.busy) return
    mail.busy = true
    mail.error = ''
    try {
      await changeEmail(mail.email.trim(), mail.password)
      toast(session.pendingEmail ? tr('确认邮件已发送到新邮箱') : session.user.email_verified ? tr('邮箱已更改') : tr('邮箱已更改，验证邮件已发送'))
      mail.email = ''
      mail.password = ''
    } catch (err) {
      mail.error = err.message
    } finally {
      mail.busy = false
    }
  }

  async function resend() {
    mail.busy = true
    try {
      await resendVerification()
      toast(tr('验证邮件已发送'))
    } catch (err) {
      toast(err.message)
    } finally {
      mail.busy = false
    }
  }

  let pw = $state({ current: '', next: '', again: '', busy: false, error: '' })

  async function savePassword(event) {
    event.preventDefault()
    if (pw.busy) return
    if (pw.next !== pw.again) {
      pw.error = tr('两次输入的新密码不一致')
      return
    }
    pw.busy = true
    pw.error = ''
    try {
      await changePassword(pw.current, pw.next)
      toast(tr('密码已修改，其他设备已退出登录'))
      pw = { current: '', next: '', again: '', busy: false, error: '' }
    } catch (err) {
      pw.error = err.message
    } finally {
      pw.busy = false
    }
  }

  let rename = $state({ username: '', password: '', busy: false, error: '' })

  async function saveUsername(event) {
    event.preventDefault()
    if (rename.busy) return
    rename.busy = true
    rename.error = ''
    try {
      await changeUsername(rename.username.trim(), rename.password)
      toast(tr('用户名已更改'))
      rename = { username: '', password: '', busy: false, error: '' }
    } catch (err) {
      rename.error = err.code === 'too_soon' ? tr('用户名 7 天内只能更改一次') : err.code === 'username_taken' ? tr('这个用户名已被占用') : err.message
    } finally {
      rename.busy = false
    }
  }

  // Which notifications also come by mail.
  const mailKinds = $derived([
    ['reply', tr('有人回复我的帖子')],
    ['quote', tr('有人引用我的回复')],
    ['mention', tr('有人 @ 提到我')],
    ['like', tr('有人赞了我的帖子或回复')],
    ['watching', tr('我关注的帖子有新回复')],
    ['new_post', tr('我关注的版块有新帖')],
    ['following', tr('我关注的人发了新帖')],
  ])
  let mailing = $state({ kinds: null, busy: false })

  $effect(() => {
    if (session.user?.id && site.mail) loadMailKinds()
  })

  async function loadMailKinds() {
    try {
      mailing.kinds = (await api('GET', '/api/v1/me/notification-settings')).mail
    } catch {
      mailing.kinds = null
    }
  }

  async function toggleMailKind(kind, on) {
    const next = on ? [...mailing.kinds, kind] : mailing.kinds.filter((k) => k !== kind)
    mailing.busy = true
    try {
      mailing.kinds = (await api('PUT', '/api/v1/me/notification-settings', { body: { mail: next } })).mail
      toast(tr('邮件通知设置已保存'))
    } catch (err) {
      toast(err.message)
    } finally {
      mailing.busy = false
    }
  }

  let leaving = $state(false)

  async function leaveEverywhere() {
    leaving = true
    try {
      await logoutEverywhere()
      toast(tr('已在所有设备上退出登录'))
    } catch (err) {
      toast(err.message)
    } finally {
      leaving = false
    }
  }

  let closing = $state({ open: false, password: '', busy: false, error: '' })

  async function close(event) {
    event.preventDefault()
    closing.busy = true
    closing.error = ''
    try {
      await closeAccount(closing.password)
      closing.open = false
      navigate('/')
      toast(tr('账号已注销'))
    } catch (err) {
      closing.error = err.status === 403 ? tr('密码不对') : err.code === 'last_admin' ? tr('你是唯一的管理员，请先让别人成为管理员') : err.message
    } finally {
      closing.busy = false
    }
  }

  async function save(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      const body = {
        display_name: form.displayName.trim(),
        bio: form.bio.trim(),
        website: form.website.trim(),
        github: form.github.trim().replace(/^@/, ''),
        location: form.location.trim(),
      }
      updateUser(await api('PATCH', '/api/v1/me', { body }))
      toast(tr('已保存'))
    } catch (err) {
      error = err.code === 'invalid_website' ? tr('网站要以 http:// 或 https:// 开头') : err.status === 422 && /github/.test(err.message) ? tr('GitHub 用户名不对') : err.message
    } finally {
      busy = false
    }
  }
</script>

<Page title={tr('个人资料')}>
  {#if !session.user}
    <div class="state">
      <p>{tr('登录后可以修改个人资料。')}</p>
      <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
    </div>
  {:else}
    <section class="language-setting" aria-labelledby="language-setting">
      <div>
        <h2 id="language-setting">{tr('界面语言')}</h2>
        <p class="muted">{tr('立即生效，仅保存在此浏览器。')}</p>
      </div>
      <div><LanguageSelect showLabel={false} /></div>
    </section>
    <form onsubmit={save}>
      <div class="avatar">
        <button type="button" class="avatar-picker" aria-label={tr('更换头像')} title={tr('选择头像')} disabled={avatarBusy} onclick={() => (avatarOpen = true)}><Avatar user={session.user} size={64} /></button>
        <div>
          <div class="buttons">
            <button class="btn small" type="button" disabled={avatarBusy} onclick={() => (avatarOpen = true)}>{tr('选择头像')}</button>
            <button class="btn small" type="button" disabled={avatarBusy} onclick={() => picker.click()}>
              {avatarBusy ? tr('处理中…') : tr('上传头像')}
            </button>
            {#if session.user.avatar_url}
              <button class="btn plain small" type="button" disabled={avatarBusy} onclick={clearAvatar}>{tr('恢复默认')}</button>
            {/if}
          </div>
          <p class="muted">{tr('PNG、JPEG、GIF 或 WebP，不超过 5 MB，建议用方形图片。')}</p>
        </div>
        <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden aria-label={tr('选择头像图片')} bind:this={picker} onchange={pickAvatar} />
      </div>
      <label class="field">
        <span>{tr('昵称')}</span>
        <input class="input" bind:value={form.displayName} required maxlength="64" />
      </label>
      <label class="field">
        <span>{tr('简介（显示在你的主页上）')}</span>
        <textarea class="input" rows="4" bind:value={form.bio} maxlength="500"></textarea>
      </label>
      <label class="field">
        <span>{tr('个人网站')}</span>
        <input class="input" type="url" bind:value={form.website} maxlength="200" placeholder="https://" />
      </label>
      <div class="pair">
        <label class="field">
          <span>{tr('GitHub 用户名')}</span>
          <input class="input" bind:value={form.github} maxlength="40" autocomplete="off" spellcheck="false" />
        </label>
        <label class="field">
          <span>{tr('所在地')}</span>
          <input class="input" bind:value={form.location} maxlength="64" />
        </label>
      </div>
      {#if error}
        <p class="error-text" role="alert">{error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={busy || !form.displayName.trim()}>{busy ? tr('保存中…') : tr('保存')}</button>
        <a class="btn" href={userPath(session.user.username)} onclick={link}>{tr('查看我的主页')}</a>
      </div>
    </form>

    <form class="section" onsubmit={saveUsername} aria-labelledby="username-heading">
      <h2 id="username-heading">{tr('用户名')}</h2>
      <p class="muted">{tr('现在是 @')}{session.user.username}{tr('。更改后，旧用户名可以被别人注册，指向旧主页的链接会失效；7 天内只能改一次。')}</p>
      <label class="field">
        <span>{tr('新用户名（3–32 位字母、数字、下划线或连字符）')}</span>
        <input class="input" autocomplete="username" bind:value={rename.username} required pattern="[A-Za-z0-9_\-]{'{'}3,32{'}'}" maxlength="32" />
      </label>
      <label class="field">
        <span>{tr('当前密码')}</span>
        <input class="input" type="password" autocomplete="current-password" bind:value={rename.password} required maxlength="72" />
      </label>
      {#if rename.error}
        <p class="error-text" role="alert">{rename.error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={rename.busy || !rename.username.trim() || !rename.password}>{tr('更改用户名')}</button>
      </div>
    </form>

    <form class="email" onsubmit={saveEmail} aria-labelledby="email-heading">
      <h2 id="email-heading">{tr('邮箱')}</h2>
      <p class="current">
        <span>{session.user.email}</span>
        {#if session.user.email_verified}
          <span class="tag ok">{tr('已验证')}</span>
        {:else}
          <span class="tag warn">{tr('未验证')}</span>
          <button class="btn small" type="button" disabled={mail.busy} onclick={resend}>{tr('重新发送验证邮件')}</button>
        {/if}
      </p>
      {#if session.pendingEmail}
        <p class="muted">{tr('正在更改为')} {session.pendingEmail}{tr('：打开发到新邮箱的链接后生效，在那之前仍使用上面的邮箱。')}</p>
      {/if}
      <label class="field">
        <span>{tr('新邮箱')}</span>
        <input class="input" type="email" autocomplete="email" bind:value={mail.email} required maxlength="254" />
      </label>
      <label class="field">
        <span>{tr('当前密码')}</span>
        <input class="input" type="password" autocomplete="current-password" bind:value={mail.password} required maxlength="72" />
      </label>
      {#if mail.error}
        <p class="error-text" role="alert">{mail.error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={mail.busy || !mail.email.trim() || !mail.password}>{tr('更改邮箱')}</button>
      </div>
    </form>

    <form class="password" onsubmit={savePassword} aria-labelledby="password-heading">
      <h2 id="password-heading">{tr('密码')}</h2>
      <p class="muted">{tr('修改后，这个账号在其他设备上的登录会失效，当前这里保持登录。')}</p>
      <label class="field">
        <span>{tr('当前密码')}</span>
        <input class="input" type="password" autocomplete="current-password" bind:value={pw.current} required maxlength="72" />
      </label>
      <label class="field">
        <span>{tr('新密码（至少 8 位）')}</span>
        <input class="input" type="password" autocomplete="new-password" bind:value={pw.next} required minlength="8" maxlength="72" />
      </label>
      <label class="field">
        <span>{tr('再输一次新密码')}</span>
        <input class="input" type="password" autocomplete="new-password" bind:value={pw.again} required minlength="8" maxlength="72" />
      </label>
      {#if pw.error}
        <p class="error-text" role="alert">{pw.error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={pw.busy || !pw.current || pw.next.length < 8 || !pw.again}>{tr('修改密码')}</button>
      </div>
    </form>

    {#if site.mail && mailing.kinds}
      <section class="section" aria-labelledby="mail-heading">
        <h2 id="mail-heading">{tr('邮件通知')}</h2>
        <p class="muted">{tr('勾选的通知也会发到你的邮箱。通知到达约 10 分钟后才发，期间在站内看过的不再发；同一时间的多条合成一封。')}</p>
        {#each mailKinds as [kind, label]}
          <label class="check">
            <input type="checkbox" checked={mailing.kinds.includes(kind)} disabled={mailing.busy} onchange={(event) => toggleMailKind(kind, event.currentTarget.checked)} />
            {label}
          </label>
        {/each}
      </section>
    {/if}

    <section class="section" aria-labelledby="sessions-heading">
      <h2 id="sessions-heading">{tr('登录设备')}</h2>
      <p class="muted">{tr('在所有设备上退出登录，包括这里。Agent 令牌不受影响，需要的话在「Agent 令牌」页逐个吊销。')}</p>
      <div class="actions">
        <button class="btn" disabled={leaving} onclick={leaveEverywhere}>{leaving ? tr('请稍候…') : tr('退出所有设备')}</button>
      </div>
    </section>

    <section class="section" aria-labelledby="close-heading">
      <h2 id="close-heading">{tr('注销账号')}</h2>
      <p class="muted">{tr('注销后不能恢复。你发过的帖子和回复会保留，但显示为「已注销用户」；昵称、邮箱、头像、密码、Agent 令牌、通知、收藏、关注和 Webhook 都会删除。')}</p>
      <div class="actions">
        <button class="btn danger" onclick={() => (closing = { open: true, password: '', busy: false, error: '' })}>{tr('注销账号…')}</button>
      </div>
    </section>
  {/if}
</Page>

<Dialog bind:open={closing.open} title={tr('注销账号')}>
  <form onsubmit={close}>
    <p>{tr('确定注销「{0}」吗？此操作不能撤销。', session.user?.display_name)}</p>
    <label class="field">
      <span>{tr('输入密码确认')}</span>
      <input class="input" type="password" bind:value={closing.password} required autocomplete="current-password" />
    </label>
    {#if closing.error}
      <p class="error-text" role="alert">{closing.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (closing.open = false)}>{tr('取消')}</button>
      <button class="btn danger" disabled={closing.busy || !closing.password}>{closing.busy ? tr('请稍候…') : tr('注销')}</button>
    </div>
  </form>
</Dialog>

<style>
  .language-setting {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    max-width: 420px;
    padding-bottom: 20px;
    margin-bottom: 20px;
    border-bottom: 1px solid var(--border);
  }
  .language-setting h2 { margin: 0 0 4px; }
  .language-setting p { margin: 0; font-size: var(--font-size-secondary, 12px); }

  .avatar-picker { display: inline-flex; padding: 0; border: 0; border-radius: 50%; background: none; cursor: pointer; flex: none; }
  .avatar-picker:hover { outline: 3px solid var(--border-hover); outline-offset: 3px; }

  form {
    max-width: 420px;
  }

  .avatar {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 20px;
  }

  .avatar p {
    margin-top: 6px;
    font-size: var(--font-size-secondary, 12px);
  }

  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }

  .section,
  .email,
  .password {
    max-width: 420px;
    margin-top: 36px;
    padding-top: 24px;
    border-top: 1px solid var(--border);
  }

  h2 {
    margin-bottom: 10px;
    font-size: var(--font-size-body, 14px);
    font-weight: 600;
  }

  .current {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
  }

  .section .muted,
  .email .muted,
  .password .muted {
    margin-bottom: 12px;
    font-size: var(--font-size-secondary, 12px);
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 20px;
  }

  .tag.ok {
    background: var(--accent-soft);
    color: var(--accent-strong);
  }

  .tag.warn {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 0;
  }

  .check input {
    accent-color: var(--accent);
  }

  .buttons,
  .actions {
    display: flex;
    gap: 8px;
  }
</style>

<AvatarPicker bind:open={avatarOpen} onchoose={savePresetAvatar} onupload={() => picker.click()} />
