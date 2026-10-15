// Who may do what in a forum, as the server keeps it: for each action a
// list of subjects, "everyone", "users", "trust:N" (level N or above) or
// "group:ID". These help set it: presets for the usual cases, names for
// what is set, what does not add up, and what it gives one person.

export const actions = [
  { key: 'view', label: '浏览', hint: '看到版块，阅读帖子' },
  { key: 'reply', label: '回复', hint: '回复帖子' },
  { key: 'post', label: '发新帖', hint: '在版块里发布新帖' },
  { key: 'upload', label: '上传图片和附件', hint: '在这里写的内容里放自己上传的文件' },
]

const doing = { view: '浏览', reply: '回复', post: '发新帖', upload: '上传' }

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
  if (subject === 'everyone') return '所有人'
  if (subject === 'users') return '登录用户'
  const level = trustOf(subject)
  if (level !== null) return `信任 ${level} 级以上`
  const id = groupOf(subject)
  return groups.find((g) => g.id === id)?.name ?? `群组 #${id}`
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
  { key: 'public', label: '公开', hint: '所有人可看，登录用户可发帖、回复' },
  { key: 'announce', label: '公告', hint: '所有人可看，登录用户可回复，只有版主发帖' },
  { key: 'readonly', label: '只读', hint: '所有人可看，只有版主能发言' },
  { key: 'threshold', label: '门槛', hint: '所有人可看，达到信任等级才能发帖' },
  { key: 'private', label: '私有', hint: '只有指定的群组能看到和发言' },
  { key: 'custom', label: '自定义', hint: '逐项设置谁可以做什么' },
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
      return '公告：只有版主发帖'
    case 'readonly':
      return '只读'
    case 'threshold':
      return `信任 ${found.level} 级以上可发帖`
    case 'private':
      return `私有：${names(found.groups)}`
  }
  const p = normalized(perms)
  return actions.map(({ key, label }) => `${label}：${p[key].length ? names(p[key]) : '仅版主'}`).join('；')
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
      out.push(`${left.map((s) => subjectLabel(s, groups)).join('、')}能${label}，却不能浏览，实际上做不了。`)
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
    if (s === 'everyone') return '所有人都可以'
    if (s === 'users') return '登录用户都可以'
    if (trustOf(s) !== null) return `信任等级 ${who.trust_level}，达到 ${trustOf(s)} 级`
    return `在「${subjectLabel(s, groups)}」群组里`
  }
  if (who.moderator) {
    const why = who.role === 'admin' ? '管理员，不受限制' : who.role === 'moderator' ? '全站版主，不受限制' : '这个版块的版主，不受限制'
    return actions.map(({ key, label }) => ({ key, label, ok: true, why }))
  }
  const sees = p.view.find(gives)
  return actions.map(({ key, label }) => {
    const by = p[key].find(gives)
    if (!by) {
      const why = p[key].length ? `需要：${p[key].map((s) => subjectLabel(s, groups)).join('、')}` : `只有版主能${doing[key]}`
      return { key, label, ok: false, why }
    }
    if (who.parentHidden) return { key, label, ok: false, why: '看不到上级版块' }
    if (key !== 'view' && !sees) return { key, label, ok: false, why: `${reason(by)}，但不能浏览` }
    return { key, label, ok: true, why: reason(by) }
  })
}
