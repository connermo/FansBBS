<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Download from '@lucide/svelte/icons/download'
  import { api, download } from '../lib/api.js'
  import AdminToolbar from './AdminToolbar.svelte'
  import Avatar from './Avatar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import UserActions from './UserActions.svelte'
  import { link, userPath } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime } from '../lib/time.js'
  import { roles, muted, suspended } from '../lib/users.js'

  const filters = $derived([
    { value: '', label: tr('全部用户') },
    { value: 'new', label: tr('最近 7 天注册') },
    { value: 'staff', label: tr('版主和管理员') },
    { value: 'muted', label: tr('已禁言') },
    { value: 'suspended', label: tr('已暂停') },
    { value: 'unverified', label: tr('邮箱未验证') },
    { value: 'closed', label: tr('已注销') },
  ])

  let query = $state('')
  let filter = $state('')
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0
  let exporting = $state(false)

  load(true)

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/users', { query: { q: query.trim(), filter, cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  function replace(saved) {
    const i = list.items.findIndex((u) => u.id === saved.id)
    if (i >= 0) list.items[i] = saved
  }

  async function exportUsers() {
    exporting = true
    try {
      await download('/api/v1/admin/users/export', `users-${fullTime(new Date()).slice(0, 10)}.csv`)
      toast(tr('已导出'))
    } catch (err) {
      toast(err.message)
    } finally {
      exporting = false
    }
  }

  const until = (time) => (time ? tr('至 {0}', fullTime(time).slice(0, 16)) : '')

  const columns = $derived([
    { key: 'user', label: tr('用户'), width: '22%' },
    { key: 'email', label: tr('邮箱') },
    { key: 'role', label: tr('角色'), width: '96px' },
    { key: 'trust', label: tr('信任'), width: '64px', align: 'right' },
    { key: 'state', label: tr('状态'), width: '150px' },
    { key: 'joined', label: tr('注册'), width: '100px' },
  ])
</script>

<AdminToolbar
  title={tr('用户')}
  description={tr('角色为「版主」的是全站版主，管理所有版块；只管某个版块的版主在「版块」页指定。信任等级由系统按参与情况提升，也可以手动设置，手动设过的不再自动调整。点用户的名字看详情。')}
  bind:search={query}
  searchLabel={tr('搜索用户名、昵称或邮箱')}
  onsearch={() => load(true)}
>
  <Select label={tr('筛选用户')} bind:value={filter} options={filters} onchange={() => load(true)} />
  <button class="btn" disabled={exporting} onclick={exportUsers}><Download size={15} />{exporting ? tr('导出中…') : tr('导出 CSV')}</button>
</AdminToolbar>

<DataTable
  label={tr('用户')}
  {columns}
  rows={list.items}
  loading={list.loading}
  error={list.error}
  onretry={() => load(false)}
  empty={tr('没有找到用户。')}
  more={!!list.cursor}
  onmore={() => load(false)}
  rowClass={(user) => (user.anonymized ? 'inactive' : '')}
>
  {#snippet cell(user, key)}
    {#if key === 'user'}
      <div class="who">
        <Avatar {user} size={28} />
        <div>
          <a href="/admin/users/{user.username}" onclick={link}>{user.display_name}</a>
          <div class="muted handle"><a class="profile" href={userPath(user.username)} onclick={link}>@{user.username}</a></div>
        </div>
      </div>
    {:else if key === 'email'}
      <span class="email">{user.email}</span>
      {#if !user.email_verified}<span class="tag">{tr('未验证')}</span>{/if}
    {:else if key === 'role'}
      {roles[user.role]}
    {:else if key === 'trust'}
      {user.trust_level}
    {:else if key === 'state'}
      {#if user.anonymized}<span class="tag">{tr('已注销')}</span>{/if}
      {#if muted(user)}<span class="tag warn" title={user.mute_reason}>{tr('禁言')}{until(user.muted_until)}</span>{/if}
      {#if suspended(user)}<span class="tag danger" title={user.suspend_reason}>{tr('已暂停')}{until(user.suspended_until)}</span>{/if}
      {#if !user.anonymized && !muted(user) && !suspended(user)}<span class="muted">{tr('正常')}</span>{/if}
    {:else if key === 'joined'}
      <span class="date" title={fullTime(user.created_at)}>{fullTime(user.created_at).slice(0, 10)}</span>
    {/if}
  {/snippet}
  {#snippet actions(user)}
    <UserActions {user} onchange={replace} onclosed={() => load(true)} />
  {/snippet}
</DataTable>

<style>
  .who {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .who a {
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .who a:hover {
    text-decoration: underline;
  }

  .handle {
    font-size: var(--font-size-caption, 11px);
  }

  .profile {
    font-weight: 400;
  }

  .email {
    overflow-wrap: anywhere;
  }

  .date {
    white-space: nowrap;
  }

  .tag {
    display: inline-block;
    margin: 0 4px 0 0;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    white-space: nowrap;
  }

  .tag.warn {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .tag.danger {
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
