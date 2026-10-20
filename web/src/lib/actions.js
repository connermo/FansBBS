// What the records of administrators' and moderators' actions say, in
// words: the action identifiers, the fields of their details, and what
// their targets are.
import { fullTime } from './time.js'

export const verbs = {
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
  'mail.test': '发送测试邮件',
  'mail.retry': '重发邮件',
  'auto.hide': '自动隐藏',
  'auto.mute': '自动禁言',
  'auto.review': '自动送审',
}

export const fields = {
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
  kb_excluded: '移出知识库',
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
  to: '收件人',
}

export const targetKinds = {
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
  mail: '邮件',
}

const roles = { user: '普通用户', moderator: '版主', admin: '管理员' }

export const show = (v) => {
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
export function describe(a) {
  const d = a.details ?? {}
  const keys = Object.keys(d).filter((k) => k !== 'previous')
  const word = (k, v) => (k === 'role' || (a.action === 'user.role' && k === 'previous') ? (roles[v] ?? v) : show(v))
  if ('previous' in d && keys.length === 1) {
    return `${fields[keys[0]] ?? keys[0]}：${word(keys[0], d.previous)} → ${word(keys[0], d[keys[0]])}`
  }
  return keys.map((k) => `${fields[k] ?? k}：${word(k, d[k])}`).join('，')
}

export const targetHref = (a) => {
  if (a.target_kind === 'user' && a.target) return `/u/${a.target}`
  if (a.target_kind === 'post' && a.target_id) return `/p/${a.target_id}`
  if (a.target_kind === 'forum' && a.target_id) return `/f/${a.target_id}`
  return ''
}
