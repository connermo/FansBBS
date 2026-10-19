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

  // What the action identifiers mean, in words.
  const verbs = {
    'user.role': '修改角色',
    'user.trust_level': '设置信任等级',
    'user.mute': '禁言',
    'user.unmute': '解除禁言',
    'user.suspend': '暂停账号',
    'user.unsuspend': '恢复账号',
    'user.verify_email': '标记邮箱已验证',
    'user.rename': '改用户名',
    'user.logout': '退出所有登录',
    'user.close': '注销账号',
    'user.purge': '删除账号及内容',
    'user.merge': '合并账号',
    'setting.change': '修改设置',
    'invite.create': '新建邀请',
    'invite.revoke': '撤销邀请',
    'forum.create': '新建版块',
    'forum.update': '修改版块',
    'forum.moderators': '指定版主',
    'forum.delete': '删除版块',
    'forum.arrange': '调整版块顺序',
    'forum.access': '设置版块权限',
    'forum_group.create': '新建版块分组',
    'forum_group.update': '修改版块分组',
    'forum_group.delete': '删除版块分组',
    'group.create': '新建群组',
    'group.update': '修改群组',
    'group.delete': '删除群组',
    'group.add_member': '加入群组成员',
    'group.remove_member': '移出群组成员',
    'badge.create': '新建勋章',
    'badge.update': '修改勋章',
    'badge.delete': '删除勋章',
    'badge.grant': '授予勋章',
    'badge.revoke': '收回勋章',
    'tag.create': '新建标签',
    'tag.update': '修改标签',
    'tag.delete': '删除标签',
    'tag_group.create': '新建标签分组',
    'tag_group.update': '修改标签分组',
    'tag_group.delete': '删除标签分组',
    'token.ban': '封禁令牌',
    'report.resolved': '处理举报',
    'report.dismissed': '驳回举报',
    'report.open': '重新打开举报',
    'review.approve': '审核通过',
    'review.reject': '审核拒绝',
    'post.moderate': '处理帖子',
    'post.edit': '编辑他人帖子',
    'post.delete': '删除他人帖子',
    'comment.delete': '删除他人回复',
    'word.add': '添加敏感词',
    'word.remove': '删除敏感词',
    'auto.hide': '自动隐藏',
    'auto.mute': '自动禁言',
    'auto.review': '自动送审',
  }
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
    { value: 'auto.', label: '系统自动' },
  ]
  const fields = {
    role: '角色',
    trust_level: '信任等级',
    until: '至',
    reason: '原因',
    username: '用户名',
    into: '合并到',
    value: '值',
    note: '备注',
    max_uses: '可用次数',
    expires_at: '到期',
    usernames: '版主',
    name: '名称',
    description: '简介',
    slug: '标识',
    position: '位置',
    color: '颜色',
    icon: '图标',
    parent_id: '上级版块',
    group_id: '分组',
    sessions: '设备数',
    view: '可见',
    reply: '可回复',
    post: '可发帖',
    upload: '可上传',
    messageable: '可私信',
    tier: '等级',
    rule: '规则',
    threshold: '阈值',
    enabled: '启用',
    one_per_post: '每帖一个',
    post_id: '帖子',
    comment_id: '回复',
    pinned: '置顶',
    pinned_globally: '全站置顶',
    pinned_until: '置顶至',
    featured: '加精',
    forum_id: '移到版块',
    closed: '关闭回复',
    close_at: '定时关闭',
    archived: '归档',
    hidden: '隐藏',
    locked: '锁定编辑',
    words: '词',
    action: '动作',
    reports: '举报数',
    reporters: '举报人数',
  }
  const roles = { user: '普通用户', moderator: '版主', admin: '管理员' }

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

  const show = (v) => {
    if (v === null || v === undefined || v === '') return '空'
    if (v === true) return '是'
    if (v === false) return '否'
    if (typeof v === 'string' && /^\d{4}-\d\d-\d\dT/.test(v)) return fullTime(v).slice(0, 16)
    if (Array.isArray(v)) return v.length ? v.join('、') : '无'
    if (typeof v === 'object') return JSON.stringify(v)
    return String(v)
  }

  // One line for what an action changed: "角色：普通用户 → 版主", or each
  // field with its value.
  function describe(a) {
    const d = a.details ?? {}
    const keys = Object.keys(d).filter((k) => k !== 'previous')
    const word = (k, v) => (k === 'role' || (a.action === 'user.role' && k === 'previous') ? (roles[v] ?? v) : show(v))
    if ('previous' in d && keys.length === 1) {
      return `${fields[keys[0]] ?? keys[0]}：${word(keys[0], d.previous)} → ${word(keys[0], d[keys[0]])}`
    }
    return keys.map((k) => `${fields[k] ?? k}：${word(k, d[k])}`).join('，')
  }

  const targetHref = (a) => {
    if (a.target_kind === 'user' && a.target) return userPath(a.target)
    if (a.target_kind === 'post' && a.target_id) return `/p/${a.target_id}`
    if (a.target_kind === 'forum' && a.target_id) return `/f/${a.target_id}`
    return ''
  }
  const targetKinds = {
    user: '用户',
    post: '帖子',
    comment: '回复',
    forum: '版块',
    forum_group: '版块分组',
    group: '群组',
    badge: '勋章',
    tag: '标签',
    tag_group: '标签分组',
    invite: '邀请',
    token: '令牌',
    report: '举报',
    setting: '设置',
    word: '敏感词',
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
    font-size: 11px;
    font-weight: 600;
  }

  .details {
    color: var(--muted);
    overflow-wrap: anywhere;
  }
</style>
