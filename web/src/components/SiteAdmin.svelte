<script>
  import Ban from '@lucide/svelte/icons/ban'
  // Site settings and invite links, for administrators.
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api, download } from '../lib/api.js'
  import { site } from '../lib/site.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime, relativeTime } from '../lib/time.js'
  import { copyText } from '../lib/browser.js'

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
  const inviteColumns = [
    { key: 'code', label: '邀请码', width: '110px' },
    { key: 'note', label: '备注' },
    { key: 'uses', label: '已用', width: '72px' },
    { key: 'expires', label: '到期', width: '100px' },
    { key: 'creator', label: '创建', width: '150px' },
    { key: 'state', label: '状态', width: '72px' },
  ]
  const backupColumns = [
    { key: 'time', label: '时间', width: '160px' },
    { key: 'by', label: '操作人' },
    { key: 'rows', label: '行数', width: '100px', align: 'right' },
    { key: 'size', label: '大小', width: '100px', align: 'right' },
  ]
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
      await copyText(text)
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

<AdminToolbar title="站点设置" description="改动立即生效。" />
<div class="settings">
  <div class="setting">
    <div class="text">
      <h3>注册方式</h3>
      <p class="muted">关闭公开注册后，注册框只对持有邀请链接的人开放；已有账号不受影响。</p>
    </div>
    <Select label="注册方式" value={site.registration} options={registrations} onchange={setRegistration} />
  </div>
  <div class="setting">
    <div class="text">
      <h3>发帖审核</h3>
      <p class="muted">新注册的用户信任等级为 0：注册满一天、有内容公开后升到 1，之后不再需要审核。版主和管理员发的内容不审核。待审内容在「审核」页处理。</p>
    </div>
    <Select label="发帖审核" value={site.review ?? 'off'} options={reviews} onchange={setReview} />
  </div>
</div>

<section>
  <AdminToolbar title="邀请链接" description="关闭公开注册时，只有持邀请链接的人能注册。链接只在创建时显示一次。" create="新建邀请" oncreate={() => (form.open = true)} />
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
  <DataTable
    label="邀请链接"
    columns={inviteColumns}
    rows={invites.items}
    loading={invites.loading}
    error={invites.error}
    onretry={load}
    empty="还没有邀请链接。"
    rowClass={(invite) => (status(invite) ? 'inactive' : '')}
  >
    {#snippet cell(invite, key)}
      {#if key === 'code'}
        <code>{invite.prefix}…</code>
      {:else if key === 'note'}
        {invite.note || '—'}
      {:else if key === 'uses'}
        {invite.uses}{invite.max_uses > 0 ? ` / ${invite.max_uses}` : ''}
      {:else if key === 'expires'}
        {invite.expires_at ? fullTime(invite.expires_at).slice(0, 10) : '长期有效'}
      {:else if key === 'creator'}
        @{invite.creator} · {relativeTime(invite.created_at)}
      {:else if key === 'state'}
        {#if status(invite)}<span class="tag">{status(invite)}</span>{:else}有效{/if}
      {/if}
    {/snippet}
    {#snippet actions(invite)}
      {#if !status(invite)}<button class="icon-btn row danger" aria-label="撤销" title="撤销" onclick={() => revoke(invite)}><Ban size={16} /></button>{/if}
    {/snippet}
  </DataTable>
</section>

<section>
  <AdminToolbar
    title="备份"
    description="下载整个站点的数据库（帖子、回复、私信、用户、知识库索引，以及存在数据库里的图片和附件）。文件里有密码和令牌的哈希，请妥善保存；恢复时在新数据库上运行 fansbbs restore 文件名。存在对象存储里的文件不在其中。"
    create={backingUp ? '备份中…' : '备份并下载'}
    oncreate={backup}
    busy={backingUp}
  />
  <DataTable label="备份记录" columns={backupColumns} rows={backups.items} loading={backups.loading} empty="还没有备份过。">
    {#snippet cell(b, key)}
      {#if key === 'time'}
        {fullTime(b.created_at).slice(0, 16)}
      {:else if key === 'by'}
        {b.by.display_name}
      {:else if key === 'rows'}
        {b.rows}
      {:else if key === 'size'}
        {size(b.bytes)}
      {/if}
    {/snippet}
  </DataTable>
</section>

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

<style>
  .settings {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .setting {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 24px;
    padding: 14px 16px;
  }

  .setting + .setting {
    border-top: 1px solid var(--border);
  }

  .setting h3 {
    font-size: 14px;
  }

  .setting p {
    max-width: 560px;
    margin-top: 2px;
    font-size: 13px;
  }

  .setting :global(.select) {
    flex: none;
    width: 280px;
  }

  section {
    margin-top: 32px;
  }

  .made {
    margin-bottom: 12px;
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--accent-soft);
  }

  .link {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }

  .link .input {
    flex: 1;
  }

  code {
    font-family: var(--mono);
    font-size: 13px;
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .setting {
      flex-direction: column;
      align-items: stretch;
    }

    .setting :global(.select) {
      width: auto;
    }
  }
</style>
