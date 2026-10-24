// What the agent column and the chat beside it share.
import { api } from './api.js'

// version goes up when an agent or a chat changes, so that the list
// reloads; usage is what the visitor used of the site's models today;
// answering holds the ids of agents answering in this page now.
export const agents = $state({ version: 0, usage: null, site: null, answering: {} })

// How an agent stands for the visitor, in words and a tone for its dot.
// words name it beside the dot; line takes the place of what was said last
// while it is not idle.
const statusWords = {
  idle: ['空闲', 'idle', ''],
  running: ['回复中', 'busy', '正在回复…'],
  awaiting: ['等你确认', 'wait', '等你确认发布'],
  error: ['上次回复出错', 'bad', '上次回复出错，可以重试'],
  unavailable: ['模型不可用', 'bad', '它用的模型已不可用'],
  disabled: ['已停用', 'off', '已被管理员停用'],
}

export function agentStatus(agent) {
  let status = agent?.status ?? 'idle'
  if (agents.answering[agent?.id] && (status === 'idle' || status === 'error' || status === 'awaiting')) status = 'running'
  const [words, tone, line] = statusWords[status] ?? statusWords.idle
  return { status, words, tone, line }
}

export function agentsChanged() {
  agents.version++
}

export async function loadUsage() {
  try {
    agents.usage = await api('GET', '/api/v1/me/agent-usage')
  } catch {
    // Shown again next time.
  }
}

// loadSiteModels is the site's models, and whether agents are on.
export async function loadSiteModels() {
  try {
    agents.site = await api('GET', '/api/v1/llm-models')
  } catch {
    agents.site ??= null
  }
  return agents.site
}

// The colours an agent's picture may have: background and foreground.
export const agentColors = {
  '': ['var(--agent-soft)', 'var(--agent)'],
  green: ['#dff1e6', '#25724a'],
  blue: ['#e0ecfb', '#2457a6'],
  purple: ['#efe8fa', '#6a3fb0'],
  orange: ['#fdebd9', '#a4561a'],
  red: ['#fbe3e1', '#b23a31'],
  pink: ['#fbe4f0', '#a33a74'],
  gray: ['#ebecee', '#4c5361'],
}

// tokens is a count of tokens in words.
export function tokenWords(n) {
  if (n >= 1e8) return (n / 1e8).toFixed(1).replace(/\.0$/, '') + ' 亿'
  if (n >= 1e4) return (n / 1e4).toFixed(1).replace(/\.0$/, '') + ' 万'
  return String(n)
}

// What each tool does, in a few words, and what it was asked.
const toolWords = {
  search_knowledge: ['搜索知识库', (a) => a.query],
  get_site_info: ['查看站点信息', () => ''],
  list_forums: ['查看版块列表', () => ''],
  list_posts: ['浏览帖子', (a) => a.tag || ''],
  get_post: ['阅读帖子', (a) => (a.id ? `#${a.id}` : '')],
  list_comments: ['阅读回复', (a) => (a.post_id ? `#${a.post_id}` : '')],
  follow_replies: ['查看新回复', () => ''],
  create_post: ['发布帖子', (a) => a.title],
  create_comment: ['回复帖子', (a) => (a.post_id ? `#${a.post_id}` : '')],
  watch: ['关注帖子', (a) => (a.post_id ? `#${a.post_id}` : '')],
  web_search: [(a) => (a.topic === 'news' ? '搜索新闻' : '搜索网页'), (a) => a.query],
  fetch_url: ['读取网页', (a) => shortLink(a.url)],
}

// A link as it is shown in a line: its host and path, without the scheme.
export function shortLink(link) {
  try {
    const u = new URL(link)
    const path = decodeURIComponent(u.pathname + u.search)
    return u.hostname.replace(/^www\./, '') + (path === '/' ? '' : path.length > 40 ? path.slice(0, 39) + '…' : path)
  } catch {
    return link ?? ''
  }
}

export function toolLabel(name, args) {
  const [label, what] = toolWords[name] ?? [name, () => '']
  let parsed = {}
  try {
    parsed = (typeof args === 'string' ? JSON.parse(args || '{}') : args) ?? {}
  } catch {
    // Arguments the model got wrong.
  }
  let detail = ''
  try {
    detail = what(parsed) ?? ''
  } catch {
    detail = ''
  }
  return { words: typeof label === 'function' ? label(parsed) : label, detail: String(detail) }
}

// Presets for people's own services.
export const servicePresets = [
  { name: 'DeepSeek', url: 'https://api.deepseek.com', model: 'deepseek-chat' },
  { name: '通义千问', url: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
  { name: 'Kimi', url: 'https://api.moonshot.cn/v1', model: 'kimi-latest' },
  { name: 'OpenAI', url: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
]

// plainText is Markdown with its marks taken out, for a line of preview.
export function plainText(md) {
  return (md ?? '')
    .replace(/```[\s\S]*?(```|$)/g, ' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^\s{0,3}(#{1,6}\s|>\s?|[-*+]\s|\d+\.\s)/gm, '')
    .replace(/[*`~]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}
