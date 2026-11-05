// An agent's log: how each entry ended in words, and entries by day.

const statuses = {
  error: ['出错', 'bad'],
  limit: ['步数太多', 'bad'],
  quota: ['额度不足', 'bad'],
  missed: ['错过时间', 'bad'],
  declined: ['未执行', 'muted'],
  stopped: ['已停止', 'muted'],
  busy: ['跳过', 'muted'],
  skipped: ['跳过', 'muted'],
  awaiting: ['等你确认', 'wait'],
}

// The tag an entry shows, or null when it went as it should.
export function statusTag(status) {
  const s = statuses[status]
  return s ? { words: s[0], tone: s[1] } : null
}

export const sourceWords = { public: '别人的对话', task: '定时任务' }

// What an answer cost, in words.
export function costWords(attrs = {}) {
  const tokens = (attrs.prompt_tokens ?? 0) + (attrs.completion_tokens ?? 0)
  const parts = []
  if (tokens) parts.push(tokens >= 1000 ? `${(tokens / 1000).toFixed(1)}k tokens` : `${tokens} tokens`)
  if (attrs.tools) parts.push(`${attrs.tools} 次工具`)
  if (attrs.ms) parts.push(attrs.ms >= 1000 ? `${(attrs.ms / 1000).toFixed(1)} 秒` : `${attrs.ms} 毫秒`)
  return parts.join(' · ')
}

const day = (iso) => {
  const d = new Date(iso)
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`
}

// Entries under the day they are from, in the order given.
export function byDay(items, now = new Date()) {
  const today = day(now)
  const previous = new Date(now)
  previous.setDate(previous.getDate() - 1)
  const yesterday = day(previous)
  const groups = []
  for (const item of items) {
    const key = day(item.ts)
    let g = groups.at(-1)
    if (!g || g.key !== key) {
      const d = new Date(item.ts)
      const label = key === today ? '今天' : key === yesterday ? '昨天' : `${d.getMonth() + 1} 月 ${d.getDate()} 日`
      g = { key, label, items: [] }
      groups.push(g)
    }
    g.items.push(item)
  }
  return groups
}
