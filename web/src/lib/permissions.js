import { tr } from './i18n.svelte.js'
// Who may do what in a forum, as the server keeps it: for each action a
// list of subjects, "everyone", "users", "trust:N" (level N or above) or
// "group:ID". These help set it: presets for the usual cases, names for
// what is set, what does not add up, and what it gives one person.

export const actions = [
  { key: 'view', get label() { return tr('浏览') }, get hint() { return tr('看到版块，阅读帖子') } },
  { key: 'reply', get label() { return tr('回复') }, get hint() { return tr('回复帖子') } },
  { key: 'post', get label() { return tr('发新帖') }, get hint() { return tr('在版块里发布新帖') } },
  { key: 'upload', get label() { return tr('上传图片和附件') }, get hint() { return tr('在这里写的内容里放自己上传的文件') } },
]

const doing = { get view() { return tr('浏览') }, get reply() { return tr('回复') }, get post() { return tr('发新帖') }, get upload() { return tr('上传') } }

export function blank() {
  return { view: [], reply: [], post: [], upload: [] }
}

export function trustOf(subject) {
  return subject.startsWith('trust:') ? Number(subject.slice(6)) : null
}

export function groupOf(subject) {
  return subject.startsWith('group:') ? Number(subject.slice(6)) : null
}

// groups are { id, name }.
export function subjectLabel(subject, groups = []) {
  if (subject === 'everyone') return tr('所有人')
  if (subject === 'users') return tr('登录用户')
  const level = trustOf(subject)
  if (level !== null) return tr('信任 {0} 级以上', level)
  const id = groupOf(subject)
  return groups.find((g) => g.id === id)?.name ?? tr('群组 #{0}', id)
}

// Everyone first, then those signed in, trust levels upwards, then groups.
function rank(subject) {
  if (subject === 'everyone') return [0, 0]
  if (subject === 'users') return [1, 0]
  const level = trustOf(subject)
  return level !== null ? [2, level] : [3, groupOf(subject)]
}

export function sorted(list) {
  return [...new Set(list)].sort((a, b) => {
    const [x, y] = [rank(a), rank(b)]
    return x[0] - y[0] || x[1] - y[1]
  })
}

export function normalized(perms) {
  return Object.fromEntries(actions.map(({ key }) => [key, sorted(perms[key] ?? [])]))
}

const same = (a, b) => a.length === b.length && a.every((s, i) => s === b[i])

function equal(a, b) {
  const [x, y] = [normalized(a), normalized(b)]
  return actions.every(({ key }) => same(x[key], y[key]))
}

// The presets. level is the trust level for threshold, groups the group
// subjects for private.
export const presets = [
  { key: 'public', get label() { return tr('公开') }, get hint() { return tr('所有人可看，登录用户可发帖、回复') } },
  { key: 'announce', get label() { return tr('公告') }, get hint() { return tr('所有人可看，登录用户可回复，只有版主发帖') } },
  { key: 'readonly', get label() { return tr('只读') }, get hint() { return tr('所有人可看，只有版主能发言') } },
  { key: 'threshold', get label() { return tr('门槛') }, get hint() { return tr('所有人可看，达到信任等级才能发帖') } },
  { key: 'private', get label() { return tr('私有') }, get hint() { return tr('只有指定的群组能看到和发言') } },
  { key: 'custom', get label() { return tr('自定义') }, get hint() { return tr('逐项设置谁可以做什么') } },
]

export function preset(key, { level = 2, groups = [] } = {}) {
  switch (key) {
    case 'public':
      return { view: ['everyone'], reply: ['users'], post: ['users'], upload: ['users'] }
    case 'announce':
      return { view: ['everyone'], reply: ['users'], post: [], upload: ['users'] }
    case 'readonly':
      return { view: ['everyone'], reply: [], post: [], upload: [] }
    case 'threshold':
      return { view: ['everyone'], reply: ['users'], post: [`trust:${level}`], upload: [`trust:${level}`] }
    case 'private':
      return { view: [...groups], reply: [...groups], post: [...groups], upload: [...groups] }
  }
  return null
}

// Which preset the permissions are, with its level or groups.
export function detect(perms) {
  for (const key of ['public', 'announce', 'readonly']) {
    if (equal(perms, preset(key))) return { key }
  }
  const level = trustOf(perms.post?.[0] ?? '')
  if (level !== null && equal(perms, preset('threshold', { level }))) return { key: 'threshold', level }
  const groups = sorted(perms.view ?? [])
  if (groups.length && groups.every((s) => groupOf(s) !== null) && equal(perms, preset('private', { groups }))) {
    return { key: 'private', groups }
  }
  return { key: 'custom' }
}

// One line for the list of forums: empty for the usual public forum.
export function summary(perms, groups = []) {
  const found = detect(perms)
  const names = (list) => list.map((s) => subjectLabel(s, groups)).join('、')
  switch (found.key) {
    case 'public':
      return ''
    case 'announce':
      return tr('公告：只有版主发帖')
    case 'readonly':
      return tr('只读')
    case 'threshold':
      return tr('信任 {0} 级以上可发帖', found.level)
    case 'private':
      return tr('私有：{0}', names(found.groups))
  }
  const p = normalized(perms)
  return actions.map(({ key, label }) => `${label}：${p[key].length ? names(p[key]) : tr('仅版主')}`).join('；')
}

// Whether every person subject a takes in is also taken in by one of list.
function covered(a, list) {
  return list.some((b) => {
    if (b === 'everyone' || a === b) return true
    if (b === 'users') return a !== 'everyone'
    const [x, y] = [trustOf(a), trustOf(b)]
    return x !== null && y !== null && x >= y
  })
}

// What does not add up: those given an action without viewing, who then
// cannot do it.
export function problems(perms, groups = []) {
  const p = normalized(perms)
  const out = []
  for (const { key, label } of actions.slice(1)) {
    const left = p[key].filter((s) => !covered(s, p.view))
    if (left.length) {
      out.push(tr('{0}能{1}，却不能浏览，实际上做不了。', left.map((s) => subjectLabel(s, groups)).join('、'), label))
    }
  }
  return out
}

// What the permissions give one person, action by action: { key, label,
// ok, why }. who is { role, trust_level, group_ids } and the forum's
// moderator; parentHidden says the parent forum is out of their sight.
export function explain(perms, who, groups = []) {
  const p = normalized(perms)
  const gives = (s) =>
    s === 'everyone' || s === 'users' || (trustOf(s) !== null && who.trust_level >= trustOf(s)) || who.group_ids.includes(groupOf(s))
  const reason = (s) => {
    if (s === 'everyone') return tr('所有人都可以')
    if (s === 'users') return tr('登录用户都可以')
    if (trustOf(s) !== null) return tr('信任等级 {0}，达到 {1} 级', who.trust_level, trustOf(s))
    return tr('在「{0}」群组里', subjectLabel(s, groups))
  }
  if (who.moderator) {
    const why = who.role === 'admin' ? tr('管理员，不受限制') : who.role === 'moderator' ? tr('全站版主，不受限制') : tr('这个版块的版主，不受限制')
    return actions.map(({ key, label }) => ({ key, label, ok: true, why }))
  }
  const sees = p.view.find(gives)
  return actions.map(({ key, label }) => {
    const by = p[key].find(gives)
    if (!by) {
      const why = p[key].length ? tr('需要：{0}', p[key].map((s) => subjectLabel(s, groups)).join('、')) : tr('只有版主能{0}', doing[key])
      return { key, label, ok: false, why }
    }
    if (who.parentHidden) return { key, label, ok: false, why: tr('看不到上级版块') }
    if (key !== 'view' && !sees) return { key, label, ok: false, why: tr('{0}，但不能浏览', reason(by)) }
    return { key, label, ok: true, why: reason(by) }
  })
}
