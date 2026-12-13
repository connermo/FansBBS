import { tr } from './i18n.svelte.js'
// What the records of administrators' and moderators' actions say, in
// words: the action identifiers, the fields of their details, and what
// their targets are.
import { fullTime } from './time.js'

export const verbs = {
  get 'user.role'() { return tr('修改角色') },
  get 'user.trust_level'() { return tr('设置信任等级') },
  get 'user.mute'() { return tr('禁言') },
  get 'user.unmute'() { return tr('解除禁言') },
  get 'user.suspend'() { return tr('暂停账号') },
  get 'user.unsuspend'() { return tr('恢复账号') },
  get 'user.verify_email'() { return tr('标记邮箱已验证') },
  get 'user.rename'() { return tr('改用户名') },
  get 'user.logout'() { return tr('退出所有登录') },
  get 'user.close'() { return tr('注销账号') },
  get 'user.purge'() { return tr('删除账号及内容') },
  get 'user.merge'() { return tr('合并账号') },
  get 'setting.change'() { return tr('修改设置') },
  get 'invite.create'() { return tr('新建邀请') },
  get 'invite.revoke'() { return tr('撤销邀请') },
  get 'forum.create'() { return tr('新建版块') },
  get 'forum.update'() { return tr('修改版块') },
  get 'forum.moderators'() { return tr('指定版主') },
  get 'forum.delete'() { return tr('删除版块') },
  get 'forum.arrange'() { return tr('调整版块顺序') },
  get 'forum.access'() { return tr('设置版块权限') },
  get 'forum_group.create'() { return tr('新建版块分组') },
  get 'forum_group.update'() { return tr('修改版块分组') },
  get 'forum_group.delete'() { return tr('删除版块分组') },
  get 'group.create'() { return tr('新建群组') },
  get 'group.update'() { return tr('修改群组') },
  get 'group.delete'() { return tr('删除群组') },
  get 'group.add_member'() { return tr('加入群组成员') },
  get 'group.remove_member'() { return tr('移出群组成员') },
  get 'badge.create'() { return tr('新建勋章') },
  get 'badge.update'() { return tr('修改勋章') },
  get 'badge.delete'() { return tr('删除勋章') },
  get 'badge.grant'() { return tr('授予勋章') },
  get 'badge.revoke'() { return tr('收回勋章') },
  get 'tag.create'() { return tr('新建标签') },
  get 'tag.update'() { return tr('修改标签') },
  get 'tag.delete'() { return tr('删除标签') },
  get 'tag_group.create'() { return tr('新建标签分组') },
  get 'tag_group.update'() { return tr('修改标签分组') },
  get 'tag_group.delete'() { return tr('删除标签分组') },
  get 'token.ban'() { return tr('封禁令牌') },
  get 'report.resolved'() { return tr('处理举报') },
  get 'report.dismissed'() { return tr('驳回举报') },
  get 'report.open'() { return tr('重新打开举报') },
  get 'review.approve'() { return tr('审核通过') },
  get 'review.reject'() { return tr('审核拒绝') },
  get 'post.moderate'() { return tr('处理帖子') },
  get 'post.edit'() { return tr('编辑他人帖子') },
  get 'post.delete'() { return tr('删除他人帖子') },
  get 'comment.delete'() { return tr('删除他人回复') },
  get 'word.add'() { return tr('添加敏感词') },
  get 'word.remove'() { return tr('删除敏感词') },
  get 'mail.test'() { return tr('发送测试邮件') },
  get 'mail.retry'() { return tr('重发邮件') },
  get 'auto.hide'() { return tr('自动隐藏') },
  get 'auto.mute'() { return tr('自动禁言') },
  get 'auto.review'() { return tr('自动送审') },
}

export const fields = {
  get role() { return tr('角色') },
  get trust_level() { return tr('信任等级') },
  get until() { return tr('至') },
  get reason() { return tr('原因') },
  get username() { return tr('用户名') },
  get into() { return tr('合并到') },
  get value() { return tr('值') },
  get note() { return tr('备注') },
  get max_uses() { return tr('可用次数') },
  get expires_at() { return tr('到期') },
  get usernames() { return tr('版主') },
  get name() { return tr('名称') },
  get description() { return tr('简介') },
  get slug() { return tr('标识') },
  get position() { return tr('位置') },
  get color() { return tr('颜色') },
  get icon() { return tr('图标') },
  get parent_id() { return tr('上级版块') },
  get group_id() { return tr('分组') },
  get sessions() { return tr('设备数') },
  get view() { return tr('可见') },
  get reply() { return tr('可回复') },
  get post() { return tr('可发帖') },
  get upload() { return tr('可上传') },
  get messageable() { return tr('可私信') },
  get tier() { return tr('等级') },
  get rule() { return tr('规则') },
  get threshold() { return tr('阈值') },
  get enabled() { return tr('启用') },
  get one_per_post() { return tr('每帖一个') },
  get post_id() { return tr('帖子') },
  get comment_id() { return tr('回复') },
  get pinned() { return tr('置顶') },
  get pinned_globally() { return tr('全站置顶') },
  get pinned_until() { return tr('置顶至') },
  get featured() { return tr('加精') },
  get kb_excluded() { return tr('移出知识库') },
  get forum_id() { return tr('移到版块') },
  get closed() { return tr('关闭回复') },
  get close_at() { return tr('定时关闭') },
  get archived() { return tr('归档') },
  get hidden() { return tr('隐藏') },
  get locked() { return tr('锁定编辑') },
  get words() { return tr('词') },
  get action() { return tr('动作') },
  get reports() { return tr('举报数') },
  get reporters() { return tr('举报人数') },
  get to() { return tr('收件人') },
}

export const targetKinds = {
  get user() { return tr('用户') },
  get post() { return tr('帖子') },
  get comment() { return tr('回复') },
  get forum() { return tr('版块') },
  get forum_group() { return tr('版块分组') },
  get group() { return tr('群组') },
  get badge() { return tr('勋章') },
  get tag() { return tr('标签') },
  get tag_group() { return tr('标签分组') },
  get invite() { return tr('邀请') },
  get token() { return tr('令牌') },
  get report() { return tr('举报') },
  get setting() { return tr('设置') },
  get word() { return tr('敏感词') },
  get mail() { return tr('邮件') },
}

const roles = { get user() { return tr('普通用户') }, get moderator() { return tr('版主') }, get admin() { return tr('管理员') } }

export const show = (v) => {
  if (v === null || v === undefined || v === '') return tr('空')
  if (v === true) return tr('是')
  if (v === false) return tr('否')
  if (typeof v === 'string' && /^\d{4}-\d\d-\d\dT/.test(v)) return fullTime(v).slice(0, 16)
  if (Array.isArray(v)) return v.length ? v.join('、') : tr('无')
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
