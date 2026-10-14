// Forums nest one level deep. These put them in reading order, each parent
// followed by its sub-forums, and give them their icons.
import Book from '@lucide/svelte/icons/book'
import Bug from '@lucide/svelte/icons/bug'
import Camera from '@lucide/svelte/icons/camera'
import Cloud from '@lucide/svelte/icons/cloud'
import Code from '@lucide/svelte/icons/code'
import Cpu from '@lucide/svelte/icons/cpu'
import Database from '@lucide/svelte/icons/database'
import Gamepad from '@lucide/svelte/icons/gamepad-2'
import Globe from '@lucide/svelte/icons/globe'
import Hash from '@lucide/svelte/icons/hash'
import Lightbulb from '@lucide/svelte/icons/lightbulb'
import MessageCircle from '@lucide/svelte/icons/message-circle'
import Monitor from '@lucide/svelte/icons/monitor'
import Music from '@lucide/svelte/icons/music'
import Package from '@lucide/svelte/icons/package'
import Server from '@lucide/svelte/icons/server'
import Shield from '@lucide/svelte/icons/shield'
import Terminal from '@lucide/svelte/icons/terminal'
import Wrench from '@lucide/svelte/icons/wrench'

// The same names the server accepts.
export const forumIcons = {
  hash: Hash,
  terminal: Terminal,
  cpu: Cpu,
  monitor: Monitor,
  code: Code,
  server: Server,
  book: Book,
  'message-circle': MessageCircle,
  wrench: Wrench,
  shield: Shield,
  globe: Globe,
  cloud: Cloud,
  database: Database,
  gamepad: Gamepad,
  music: Music,
  camera: Camera,
  package: Package,
  bug: Bug,
  lightbulb: Lightbulb,
}

export const iconOf = (forum) => forumIcons[forum?.icon] ?? Hash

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
