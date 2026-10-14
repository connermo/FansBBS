<script>
  // Site settings and invite links, for administrators.
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api, download } from '../lib/api.js'
  import { site } from '../lib/site.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime, relativeTime } from '../lib/time.js'

  const registrations = [
    { value: 'open', label: '任何人都可以注册' },
    { value: 'invite', label: '只有持邀请链接的人可以注册' },
  ]

  async function setRegistration(registration) {
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { registration } }))
      toast(registration === 'invite' ? '已关闭公开注册' : '已开放注册')
    } catch (err) {
      toast(err.message)
    }
  }

  const reviews = [
    { value: 'off', label: '直接发布' },
    { value: 'new_users', label: '新用户（信任等级 0）先审后发' },
  ]

  async function setReview(review) {
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { review } }))
      toast(review === 'new_users' ? '新用户的帖子和回复将先经审核' : '已改为直接发布')
    } catch (err) {
      toast(err.message)
    }
  }

  let invites = $state({ items: [], loading: false, error: null })
  let form = $state({ open: false, note: '', maxUses: 1, days: 7, busy: false, error: '' })
  // The link of the invite just made, shown once.
  let made = $state(null)

  load()

  async function load() {
    invites.loading = true
    invites.error = null
    try {
      invites.items = (await api('GET', '/api/v1/invites')).items
    } catch (err) {
      invites.error = err
    } finally {
      invites.loading = false
    }
  }

  async function create(event) {
    event.preventDefault()
    if (form.busy) return
    form.busy = true
    form.error = ''
    try {
      const invite = await api('POST', '/api/v1/invites', {
        body: { note: form.note.trim(), max_uses: Number(form.maxUses), expires_in_days: Number(form.days) },
      })
      invites.items.unshift(invite)
      made = invite
      form = { open: false, note: '', maxUses: 1, days: 7, busy: false, error: '' }
    } catch (err) {
      form.error = err.message
    } finally {
      form.busy = false
    }
  }

  async function copy(text) {
    try {
      await navigator.clipboard.writeText(text)
      toast('邀请链接已复制')
    } catch {
      toast('复制失败，请手动选择链接复制')
    }
  }

  async function revoke(invite) {
    try {
      await api('DELETE', `/api/v1/invites/${invite.id}`)
      invite.revoked_at = new Date().toISOString()
      toast('邀请已撤销')
    } catch (err) {
      toast(err.message)
    }
  }

  const status = (invite) => {
    if (invite.revoked_at) return '已撤销'
    if (invite.expires_at && new Date(invite.expires_at) < new Date()) return '已过期'
    if (invite.max_uses > 0 && invite.uses >= invite.max_uses) return '已用完'
    return ''
  }

  // Backups are taken by downloading them; the list is the record.
  let backups = $state({ items: [], loading: true })
  let backingUp = $state(false)

  async function loadBackups() {
    try {
      backups.items = (await api('GET', '/api/v1/admin/backups')).items
    } catch (err) {
      toast(err.message)
    } finally {
      backups.loading = false
    }
  }
  loadBackups()

  async function backup() {
    backingUp = true
    try {
      const stamp = new Date().toISOString().replace(/[-:]/g, '').replace('T', '-').slice(0, 15)
      await download('/api/v1/admin/backup', `fansbbs-backup-${stamp}.zip`)
      toast('备份已下载')
      loadBackups()
    } catch (err) {
      toast(err.message)
    } finally {
      backingUp = false
    }
  }

  const size = (bytes) =>
    bytes >= 1 << 30 ? `${(bytes / (1 << 30)).toFixed(1)} GB` : bytes >= 1 << 20 ? `${(bytes / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(bytes / 1024)} KB`
</script>

<h2>注册</h2>
<div class="setting">
  <Select label="注册方式" value={site.registration} options={registrations} onchange={setRegistration} />
  <p class="muted">关闭公开注册后，注册框只对持有邀请链接的人开放；已有账号不受影响。</p>
</div>

<h2>发帖审核</h2>
<div class="setting">
  <Select label="发帖审核" value={site.review ?? 'off'} options={reviews} onchange={setReview} />
  <p class="muted">新注册的用户信任等级为 0：注册满一天、有内容公开后升到 1，之后不再需要审核。版主和管理员发的内容不审核。待审内容在「审核」页处理。</p>
</div>

<h2>
  邀请链接
  <button class="btn small" onclick={() => (form.open = true)}>新建邀请</button>
</h2>
{#if made}
  <div class="made" role="status">
    <p>邀请链接只显示这一次，请现在复制：</p>
    <div class="link">
      <input class="input" readonly value={made.link} aria-label="邀请链接" onfocus={(event) => event.currentTarget.select()} />
      <button class="btn small" onclick={() => copy(made.link)}>复制</button>
      <button class="btn plain small" onclick={() => (made = null)}>关闭</button>
    </div>
  </div>
{/if}
<ul>
  {#each invites.items as invite (invite.id)}
    <li class:inactive={status(invite)}>
      <div class="main">
        <div class="name">
          <code>{invite.prefix}…</code>
          {#if invite.note}<span>{invite.note}</span>{/if}
          {#if status(invite)}<span class="tag">{status(invite)}</span>{/if}
        </div>
        <div class="muted">
          已用 {invite.uses}{invite.max_uses > 0 ? ` / ${invite.max_uses}` : ''} 次 ·
          {invite.expires_at ? `${fullTime(invite.expires_at).slice(0, 10)} 到期` : '长期有效'} ·
          @{invite.creator} {relativeTime(invite.created_at)}创建
        </div>
      </div>
      {#if !status(invite)}
        <button class="btn small" onclick={() => revoke(invite)}>撤销</button>
      {/if}
    </li>
  {/each}
</ul>
{#if invites.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if invites.error}
  <p class="muted">{invites.error.message} <button class="btn small" onclick={load}>重试</button></p>
{:else if invites.items.length === 0}
  <p class="muted">还没有邀请链接。</p>
{/if}

<Dialog bind:open={form.open} title="新建邀请">
  <form onsubmit={create}>
    <label class="field">
      <span>备注（给谁的，只有管理员看得到）</span>
      <input class="input" bind:value={form.note} maxlength="200" />
    </label>
    <label class="field">
      <span>可注册的账号数（0 表示不限）</span>
      <input class="input" type="number" min="0" max="10000" bind:value={form.maxUses} required />
    </label>
    <label class="field">
      <span>有效天数（0 表示长期有效）</span>
      <input class="input" type="number" min="0" max="365" bind:value={form.days} required />
    </label>
    {#if form.error}
      <p class="error-text" role="alert">{form.error}</p>
    {/if}
    <div class="actions">
      <button class="btn" type="button" onclick={() => (form.open = false)}>取消</button>
      <button class="btn primary" disabled={form.busy}>{form.busy ? '请稍候…' : '创建'}</button>
    </div>
  </form>
</Dialog>

<h2>
  备份
  <button class="btn small" disabled={backingUp} onclick={backup}>{backingUp ? '备份中…' : '备份并下载'}</button>
</h2>
<p class="muted">下载整个站点的数据（所有帖子、回复、私信、用户、图片和知识库索引）。文件里有密码和令牌的哈希，请妥善保存。恢复时在新数据库上运行 <code>fansbbs restore 文件名</code>。</p>
{#if backups.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if backups.items.length === 0}
  <p class="muted">还没有备份过。</p>
{:else}
  <ul class="backups">
    {#each backups.items as b (b.id)}
      <li>
        <span>{fullTime(b.created_at).slice(0, 16)}</span>
        <span class="muted">{b.by.display_name} · {b.rows} 行 · {size(b.bytes)}</span>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .backups {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .backups li {
    display: flex;
    gap: 12px;
    padding: 6px 0;
    border-top: 1px solid var(--border);
    font-size: 13px;
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 24px 0 12px;
    font-size: 15px;
  }

  h2:first-child {
    margin-top: 0;
  }

  .setting {
    max-width: 420px;
  }

  .setting .muted {
    margin-top: 8px;
    font-size: 13px;
  }

  .made {
    margin-bottom: 12px;
    padding: 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--tint);
    font-size: 13px;
  }

  .link {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }

  .link .input {
    flex: 1;
    font-family: var(--mono);
    font-size: 12px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  li.inactive .main {
    opacity: 0.6;
  }

  .main {
    flex: 1;
    min-width: 0;
    font-size: 13px;
  }

  .name {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
  }

  code {
    font-family: var(--mono);
  }

  .tag {
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 12px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
