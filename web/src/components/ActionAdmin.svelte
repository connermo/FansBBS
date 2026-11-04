<script>
  // What administrators and moderators did, newest first: who, what, to
  // whom or what, and what changed.
  import AdminToolbar from './AdminToolbar.svelte'
  import Avatar from './Avatar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link, userPath } from '../lib/router.svelte.js'
  import { fullTime, relativeTime } from '../lib/time.js'

  import { verbs, targetKinds, describe, targetHref } from '../lib/actions.js'

  const kinds = [
    { value: '', label: '全部操作' },
    { value: 'user.', label: '用户' },
    { value: 'post.', label: '帖子' },
    { value: 'comment.', label: '回复' },
    { value: 'report.', label: '举报' },
    { value: 'review.', label: '审核' },
    { value: 'forum.', label: '版块' },
    { value: 'group.', label: '群组' },
    { value: 'badge.', label: '勋章' },
    { value: 'tag.', label: '标签' },
    { value: 'setting.', label: '设置' },
    { value: 'invite.', label: '邀请' },
    { value: 'token.', label: '令牌' },
    { value: 'word.', label: '敏感词' },
    { value: 'mail.', label: '邮件' },
    { value: 'auto.', label: '系统自动' },
  ]

  let kind = $state('')
  let actor = $state('')
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0
  const columns = [
    { key: 'time', label: '时间', width: '110px' },
    { key: 'actor', label: '操作人', width: '160px' },
    { key: 'action', label: '动作', width: '130px' },
    { key: 'target', label: '对象', width: '22%' },
    { key: 'details', label: '详情' },
  ]

  load(true)

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/admin/actions', {
        query: { action: kind, actor: actor.trim().replace(/^@/, ''), cursor: list.cursor, limit: 50 },
      })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

</script>

<AdminToolbar
  title="操作日志"
  description="管理员和版主做过的每一件事：改角色、禁言、处理帖子、改设置等，以及系统按规则自动做的处理。"
  bind:search={actor}
  searchLabel="按操作人用户名筛选"
  onsearch={() => load(true)}
>
  <Select label="操作类型" bind:value={kind} options={kinds} onchange={() => load(true)} />
</AdminToolbar>

<DataTable
  label="操作日志"
  {columns}
  rows={list.items}
  loading={list.loading}
  error={list.error}
  onretry={() => load(false)}
  empty="还没有记录。"
  more={!!list.cursor}
  onmore={() => load(false)}
>
  {#snippet cell(a, key)}
    {#if key === 'time'}
      <span class="time" title={fullTime(a.created_at)}>{relativeTime(a.created_at)}</span>
    {:else if key === 'actor'}
      {#if a.actor}
        <span class="who"><Avatar user={a.actor} size={20} /><a href={userPath(a.actor.username)} onclick={link}>{a.actor.display_name}</a></span>
      {:else}
        <span class="muted">系统</span>
      {/if}
    {:else if key === 'action'}
      {verbs[a.action] ?? a.action}
    {:else if key === 'target'}
      {#if a.target_kind}
        <span class="kind">{targetKinds[a.target_kind] ?? a.target_kind}</span>
        {#if targetHref(a)}
          <a class="target" href={targetHref(a)} onclick={link}>{a.target || '#' + a.target_id}</a>
        {:else}
          {a.target || (a.target_id ? '#' + a.target_id : '')}
        {/if}
      {/if}
    {:else if key === 'details'}
      <span class="details">{describe(a)}</span>
    {/if}
  {/snippet}
</DataTable>

<style>
  .time {
    white-space: nowrap;
  }

  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .who a,
  .target {
    color: var(--text);
    text-decoration: none;
  }

  .who a:hover,
  .target:hover {
    text-decoration: underline;
  }

  .kind {
    display: inline-block;
    margin-right: 4px;
    padding: 0 5px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .details {
    color: var(--muted);
    overflow-wrap: anywhere;
  }
</style>
