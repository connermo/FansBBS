import { tr } from './i18n.svelte.js'
import { calendarDay } from './time.js'

// What the chat with an agent works out, apart from the page.

// Text pasted longer than this becomes an attachment, as on claude.ai, so
// that the box stays readable.
export const pasteLimit = 3000
export const maxAttachments = 5
export const maxAttachmentBytes = 200 << 10

const textTypes = /^(text\/|application\/(json|xml|x-yaml|yaml|toml|javascript|x-sh|x-shellscript|sql|x-httpd-php))/
const textNames =
  /\.(txt|md|markdown|csv|tsv|json|jsonl|ya?ml|toml|ini|conf|cfg|log|xml|html?|css|scss|js|mjs|cjs|ts|tsx|jsx|svelte|vue|py|rb|go|rs|c|h|cc|cpp|hpp|java|kt|swift|php|pl|lua|sh|bash|zsh|fish|ps1|sql|diff|patch|env|gitignore|dockerfile|makefile|service|desktop|rst|tex)$/i

// Whether a file looks like text the model can read.
export function readableFile(file) {
  if (textTypes.test(file.type)) return true
  if (textNames.test(file.name)) return true
  // Files without an extension, such as Makefile or Dockerfile.
  return !file.type && !file.name.includes('.')
}

export function sizeWords(bytes) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

export const byteLength = (text) => new TextEncoder().encode(text).length

export function attachmentName(file, i) {
  return file.name || tr('粘贴的文本 {0}', i + 1)
}

// Chats under the day they were last talked in: today, yesterday, this
// week, or before. The list is kept in its order.
export function groupChats(chats, now = new Date()) {
  const today = calendarDay(now)
  const groups = []
  for (const chat of chats) {
    const days = today - calendarDay(new Date(chat.last_message_at))
    const label = days <= 0 ? tr('今天') : days === 1 ? tr('昨天') : days <= 6 ? tr('最近 7 天') : tr('更早')
    if (groups.at(-1)?.label !== label) groups.push({ label, chats: [] })
    groups.at(-1).chats.push(chat)
  }
  return groups
}

// A chat written out as Markdown, to keep or pass on.
export function chatMarkdown(agent, chat, msgs) {
  const lines = [`# ${chat?.title || tr('和 {0} 的对话', agent.name)}`, '', tr('与 {0} 的对话', agent.name), '']
  for (const m of msgs) {
    if (m.role === 'user') {
      lines.push(tr('## 我'), '')
      for (const [i, f] of (m.attachments ?? []).entries()) lines.push(tr('> 附件：{0}', attachmentName(f, i)), '')
      if (m.body) lines.push(m.body, '')
    } else if (m.role === 'assistant' && m.body) {
      lines.push(`## ${agent.name}`, '', m.body, '')
    }
  }
  return lines.join('\n').replace(/\n+$/, '\n')
}

// Seconds a thinking model thought, in words.
export function thoughtWords(ms) {
  const s = Math.max(1, Math.round(ms / 1000))
  return s < 60 ? tr('{0} 秒', s) : tr('{0} 分 {1} 秒', Math.floor(s / 60), s % 60)
}

// Keep an exchange's tool activity in one expandable block, while leaving
// explanatory messages and pending approvals at their original positions.
export function groupToolActivity(turns) {
  let group = null, userID = null
  const ensureGroup = (turn) => {
    if (!group) { group = { userID, entries: [], thoughts: [], steps: [] }; turn.toolGroup = group }
  }
  for (const turn of turns) {
    if (turn.m.role === 'user') { group = null; userID = turn.m.id; continue }
    // A live step is registered before text arrives, avoiding regrouping on
    // each reasoning delta. The renderer hides empty reasoning details.
    if ((turn.m.status === 'streaming' && !turn.m.image_generated) || turn.m.reasoning?.trim()) {
      ensureGroup(turn)
      group.thoughts.push(turn.m)
      group.steps.push({ kind: 'thought', key: `thought:${turn.m.id}`, m: turn.m, round: group.thoughts.length })
    }
    const pending = new Set(turn.pending.map((call) => call.id))
    for (const call of turn.calls) {
      if (pending.has(call.id)) continue
      ensureGroup(turn)
      const entry = { kind: 'tool', key: `${turn.m.id}:${call.id}`, call, result: turn.results[call.id], m: turn.m }
      group.entries.push(entry)
      group.steps.push(entry)
    }
  }
  const visible = turns.filter((turn) => turn.m.role === 'user' || turn.m.status === 'streaming' ||
    turn.toolGroup || turn.pending.length || turn.m.status === 'error' || turn.m.status === 'stopped' || turn.m.error || turn.m.body?.trim())
  for (let i = 0; i < visible.length; i++) {
    if (visible[i].m.role === 'assistant') visible[i].first = !visible[i - 1] || visible[i - 1].m.role === 'user'
  }
  return visible
}

export function toolActivityCounts(group, active) {
  const counts = { total: group.entries.length, running: 0, failed: 0, declined: 0, unfinished: 0 }
  for (const entry of group.entries) {
    if (!entry.result) { counts[active ? 'running' : 'unfinished']++; continue }
    try {
      const result = JSON.parse(entry.result.body)
      if (result?.error) counts.failed++
      else if (result?.declined) counts.declined++
    } catch { /* A successful tool may return plain text. */ }
  }
  return counts
}
