<script>
  import Avatar from './Avatar.svelte'
  import Page from './Page.svelte'
  import { api, uploadImage } from '../lib/api.js'
  import { link, userPath } from '../lib/router.svelte.js'
  import { session, openAuth, updateUser } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let form = $state({ displayName: '', bio: '' })
  let busy = $state(false)
  let error = $state('')

  $effect(() => {
    if (session.user) form = { displayName: session.user.display_name, bio: session.user.bio ?? '' }
  })

  let picker = $state()
  let avatarBusy = $state(false)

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
      toast('头像已更新')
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
      toast('已恢复默认头像')
    } catch (err) {
      error = err.message
    } finally {
      avatarBusy = false
    }
  }

  async function save(event) {
    event.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      updateUser(await api('PATCH', '/api/v1/me', { body: { display_name: form.displayName.trim(), bio: form.bio.trim() } }))
      toast('已保存')
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<Page title="个人资料">
  {#if !session.user}
    <div class="state">
      <p>登录后可以修改个人资料。</p>
      <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
    </div>
  {:else}
    <form onsubmit={save}>
      <div class="avatar">
        <Avatar user={session.user} size={64} />
        <div>
          <div class="buttons">
            <button class="btn small" type="button" disabled={avatarBusy} onclick={() => picker.click()}>
              {avatarBusy ? '处理中…' : '上传头像'}
            </button>
            {#if session.user.avatar_url}
              <button class="btn plain small" type="button" disabled={avatarBusy} onclick={clearAvatar}>恢复默认</button>
            {/if}
          </div>
          <p class="muted">PNG、JPEG、GIF 或 WebP，不超过 5 MB，建议用方形图片。</p>
        </div>
        <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden aria-label="选择头像图片" bind:this={picker} onchange={pickAvatar} />
      </div>
      <label class="field">
        <span>用户名（不能修改）</span>
        <input class="input" value={session.user.username} disabled />
      </label>
      <label class="field">
        <span>昵称</span>
        <input class="input" bind:value={form.displayName} required maxlength="64" />
      </label>
      <label class="field">
        <span>简介（显示在你的主页上）</span>
        <textarea class="input" rows="4" bind:value={form.bio} maxlength="500"></textarea>
      </label>
      {#if error}
        <p class="error-text" role="alert">{error}</p>
      {/if}
      <div class="actions">
        <button class="btn primary" disabled={busy || !form.displayName.trim()}>{busy ? '保存中…' : '保存'}</button>
        <a class="btn" href={userPath(session.user.username)} onclick={link}>查看我的主页</a>
      </div>
    </form>
  {/if}
</Page>

<style>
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
    font-size: 13px;
  }

  .buttons,
  .actions {
    display: flex;
    gap: 8px;
  }
</style>
