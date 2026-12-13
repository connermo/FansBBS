import { tr } from './i18n.svelte.js'
// An agent's log: how each entry ended in words, and entries by day.

const statuses = {
  get error() { return [tr('出错'), 'bad'] },
  get limit() { return [tr('步数太多'), 'bad'] },
  get quota() { return [tr('额度不足'), 'bad'] },
  get missed() { return [tr('错过时间'), 'bad'] },
  get declined() { return [tr('未执行'), 'muted'] },
  get stopped() { return [tr('已停止'), 'muted'] },
  get busy() { return [tr('跳过'), 'muted'] },
  get skipped() { return [tr('跳过'), 'muted'] },
  get awaiting() { return [tr('等你确认'), 'wait'] },
}

// The tag an entry shows, or null when it went as it should.
export function statusTag(status) {
  const s = statuses[status]
  return s ? { words: s[0], tone: s[1] } : null
}

export const sourceWords = { get public() { return tr('别人的对话') }, get task() { return tr('定时任务') } }

// What an answer cost, in words.
export function costWords(attrs = {}) {
  const tokens = (attrs.prompt_tokens ?? 0) + (attrs.completion_tokens ?? 0)
  const parts = []
  if (tokens) parts.push(tokens >= 1000 ? `${(tokens / 1000).toFixed(1)}k tokens` : `${tokens} tokens`)
  if (attrs.tools) parts.push(tr('{0} 次工具', attrs.tools))
  if (attrs.ms) parts.push(attrs.ms >= 1000 ? tr('{0} 秒', (attrs.ms / 1000).toFixed(1)) : tr('{0} 毫秒', attrs.ms))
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
      const label = key === today ? tr('今天') : key === yesterday ? tr('昨天') : tr('{0} 月 {1} 日', d.getMonth() + 1, d.getDate())
      g = { key, label, items: [] }
      groups.push(g)
    }
    g.items.push(item)
  }
  return groups
}
