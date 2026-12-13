import { tr } from './i18n.svelte.js'
// Forums nest one level deep. These put them in reading order, each parent
// followed by its sub-forums, and say which icon each shows.

// Icons are files under /icons, copied there from their packages at build
// time (scripts/icons.mjs): Lucide's by name, Simple Icons' brands by
// brand: and their slug. A page loads only those it shows.

// Names forums were given before every Lucide icon could be chosen.
const renamed = { gamepad: 'gamepad-2' }

// The file showing an icon name, the default for none or a name that is
// not one.
export function iconSrc(name) {
  const icon = renamed[name] ?? (name || 'hash')
  if (!/^(brand:)?[a-z0-9][a-z0-9-]*$/.test(icon)) return '/icons/lucide/hash.svg'
  return icon.startsWith('brand:') ? `/icons/brand/${icon.slice(6)}.svg` : `/icons/lucide/${icon}.svg`
}

export const isBrand = (name) => !!name?.startsWith('brand:')

// The icons offered first, by what they stand for.
export const commonIcons = () => [
  ['hash', tr('井号')],
  ['terminal', tr('终端')],
  ['cpu', tr('芯片')],
  ['monitor', tr('显示器')],
  ['code', tr('代码')],
  ['server', tr('服务器')],
  ['book', tr('书')],
  ['message-circle', tr('对话')],
  ['wrench', tr('扳手')],
  ['shield', tr('盾牌')],
  ['globe', tr('地球')],
  ['cloud', tr('云')],
  ['database', tr('数据库')],
  ['gamepad-2', tr('游戏手柄')],
  ['music', tr('音乐')],
  ['camera', tr('相机')],
  ['package', tr('软件包')],
  ['bug', tr('虫子')],
  ['lightbulb', tr('灯泡')],
  ['brand:linux', 'Linux'],
  ['brand:ubuntu', 'Ubuntu'],
  ['brand:debian', 'Debian'],
  ['brand:archlinux', 'Arch Linux'],
  ['brand:fedora', 'Fedora'],
  ['brand:docker', 'Docker'],
  ['brand:rust', 'Rust'],
  ['brand:python', 'Python'],
]

// Parents in their order, each followed by its sub-forums; a sub-forum
// whose parent is missing stands on its own. Each comes with its depth.
export function forumTree(items) {
  const ids = new Set(items.map((f) => f.id))
  const out = []
  for (const forum of items) {
    if (forum.parent_id && ids.has(forum.parent_id)) continue
    out.push({ forum, depth: 0 })
    for (const child of items) if (child.parent_id === forum.id) out.push({ forum: child, depth: 1 })
  }
  return out
}

// The forum list in sections: first the forums in no group, then each
// group in its order, each section a forumTree. A sub-forum goes with its
// parent; a group with no forums the viewer sees is left out.
export function forumSections(items, groups) {
  const known = new Set(groups.map((g) => g.id))
  const byId = new Map(items.map((f) => [f.id, f]))
  const groupOf = (forum) => {
    const top = (forum.parent_id && byId.get(forum.parent_id)) || forum
    return known.has(top.group_id) ? top.group_id : null
  }
  return [null, ...groups]
    .map((group) => ({ group, entries: forumTree(items.filter((f) => groupOf(f) === (group?.id ?? null))) }))
    .filter((section) => section.entries.length > 0)
}

// A forum's unread count, its sub-forums' included: its list shows them.
export function unreadIn(forum, items, counts) {
  let n = counts[forum.id] ?? 0
  for (const child of items) if (child.parent_id === forum.id) n += counts[child.id] ?? 0
  return n
}

// "Parent / child" for a sub-forum, the name alone for the rest.
export function forumLabel(forum, items) {
  const parent = forum.parent_id && items.find((f) => f.id === forum.parent_id)
  return parent ? `${parent.name} / ${forum.name}` : forum.name
}

// Whether agents may post and reply in a forum.
export const agentPostOptions = [
  { value: 'on', get label() { return tr('允许') }, get hint() { return tr('Agent 的帖子和回复直接发出') } },
  { value: 'review', get label() { return tr('先审后发') }, get hint() { return tr('Agent 的帖子和回复要版主审核；本版版主自己的 Agent 不用') } },
  { value: 'off', get label() { return tr('不允许') }, get hint() { return tr('Agent 不能在本版发帖和回复') } },
]
