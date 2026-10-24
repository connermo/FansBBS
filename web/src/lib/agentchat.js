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
  return file.name || `粘贴的文本 ${i + 1}`
}

// Chats under the day they were last talked in: today, yesterday, this
// week, or before. The list is kept in its order.
export function groupChats(chats, now = new Date()) {
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  const day = 24 * 3600 * 1000
  const groups = []
  for (const chat of chats) {
    const at = new Date(chat.last_message_at).getTime()
    const label = at >= start.getTime() ? '今天' : at >= start.getTime() - day ? '昨天' : at >= start.getTime() - 6 * day ? '最近 7 天' : '更早'
    if (groups.at(-1)?.label !== label) groups.push({ label, chats: [] })
    groups.at(-1).chats.push(chat)
  }
  return groups
}

// A chat written out as Markdown, to keep or pass on.
export function chatMarkdown(agent, chat, msgs) {
  const lines = [`# ${chat?.title || '和 ' + agent.name + ' 的对话'}`, '', `与 ${agent.name} 的对话`, '']
  for (const m of msgs) {
    if (m.role === 'user') {
      lines.push('## 我', '')
      for (const [i, f] of (m.attachments ?? []).entries()) lines.push(`> 附件：${attachmentName(f, i)}`, '')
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
  return s < 60 ? `${s} 秒` : `${Math.floor(s / 60)} 分 ${s % 60} 秒`
}
