// What the agent column and the chat beside it share.
import { api } from './api.js'
import { loadUnread } from './feed.svelte.js'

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
  awaiting: ['等你确认', 'wait', '等你确认一个操作'],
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

// Green means unread, independently of whether the agent is idle or busy.
export function agentIndicator(agent) {
 if (agent?.unread) return { tone: 'unread', words: '有未读消息' }
 const { tone, words } = agentStatus(agent)
 return { tone, words }
}

export function agentsChanged() {
  agents.version++
  loadUnread()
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
 list_todos: ['查看待办', () => ''],
 get_todo: ['阅读待办', (a) => `#${a.id}`],
 list_todo_labels: ['查看待办标签', () => ''],
 create_todo: ['创建待办', (a) => a.title],
 update_todo: ['修改待办', (a) => `#${a.id}`],
 delete_todo: ['删除待办', (a) => `#${a.id}`],
 act_on_todo: ['处理或回复待办', (a) => `#${a.id}`],
  search_knowledge: ['搜索知识库', (a) => a.query],
  get_site_info: ['查看站点信息', () => ''],
  list_forums: ['查看版块列表', () => ''],
  list_posts: ['浏览帖子', (a) => a.tag || ''],
  get_post: ['阅读帖子', (a) => (a.id ? `#${a.id}` : '')],
  list_comments: ['阅读回复', (a) => (a.post_id ? `#${a.post_id}` : '')],
  follow_replies: ['查看新回复', () => ''],
  create_post: ['发布帖子', (a) => a.title],
  create_comment: ['回复帖子', (a) => (a.post_id ? `#${a.post_id}` : '')],
  watch: [(a) => (a.forum_id ? '关注版块' : '关注帖子'), (a) => `#${a.post_id || a.forum_id || ''}`],
  update_post: ['修改帖子', (a) => (a.id ? `#${a.id}` : '')],
  delete_post: ['删除帖子', (a) => (a.id ? `#${a.id}` : '')],
  update_comment: ['修改回复', (a) => (a.id ? `#${a.id}` : '')],
  delete_comment: ['删除回复', (a) => (a.id ? `#${a.id}` : '')],
  moderate_post: ['处理帖子', (a) => (a.id ? `#${a.id}` : '')],
  list_messages: ['查看私信', () => ''],
  read_messages: ['阅读私信', (a) => (a.conversation_id ? `#${a.conversation_id}` : '')],
  send_message: ['发私信', (a) => a.title || (a.conversation_id ? `#${a.conversation_id}` : '')],
  create_forum_group: ['新建版块组', (a) => a.name],
  create_forum: ['新建版块', (a) => a.name],
  update_forum: ['修改版块', (a) => (a.id ? `#${a.id}` : '')],
  list_tasks: ['查看定时任务', () => ''],
  create_task: ['新建定时任务', (a) => a.name],
  update_task: ['修改定时任务', (a) => a.name || (a.id ? `#${a.id}` : '')],
  delete_task: ['删除定时任务', (a) => (a.id ? `#${a.id}` : '')],
  web_search: [(a) => (a.topic === 'news' ? '搜索新闻' : '搜索网页'), (a) => a.query],
  fetch_url: ['读取网页', (a) => shortLink(a.url)],
  preview_github_updates: ['试跑 GitHub 采集方案', (a) => `${a.repositories?.length || 0} 个仓库`],
  execute_javascript: ['编写并试跑准备程序', (a) => a.name],
  attach_task_script: ['复用准备程序', (a) => `#${a.id}`],
  list_task_scripts: ['查看准备程序目录', () => ''],
  get_task_script: ['读取准备程序', (a) => `#${a.id}`],
  detach_task_script: ['停用准备程序', () => ''],
  delete_task_script: ['删除未使用的准备程序', (a) => `#${a.id}`],
}

// What the agent asks to do, for the card that waits on the person: what
// it says, the button that does it, and whether that cannot be undone.
const asks = {
 create_todo: ['创建待办', '创建'],
 update_todo: ['修改待办', '修改'],
 delete_todo: ['删除待办及其回复和处理记录', '删除', true],
 act_on_todo: ['处理或回复待办', '确认'],
  create_post: ['发布帖子', '发布'],
  create_comment: ['回复帖子', '回复'],
  watch: ['替你关注', '关注'],
  update_post: ['修改帖子', '修改'],
  update_comment: ['修改回复', '修改'],
  delete_post: ['删除帖子，连同它的回复', '删除', true],
  delete_comment: ['删除回复', '删除', true],
  moderate_post: ['处理帖子', '确定'],
  send_message: ['发私信', '发送'],
  create_forum_group: ['新建版块组', '新建'],
  create_forum: ['新建版块', '新建'],
  update_forum: ['修改版块', '修改'],
  create_task: ['给自己设一个定时任务', '新建'],
  update_task: ['修改它的定时任务', '修改'],
  delete_task: ['删除它的定时任务', '删除', true],
}

// Whether a call is one that waits for the person.
export function waits(name) {
  return name in asks
}

export function askFor(name) {
  const [what, button, danger] = asks[name] ?? ['调用「' + name + '」', '确定']
  return { what, button, danger: !!danger }
}

const watchLevels = { watching: '关注每条回复', normal: '只在被回复、引用和提到时通知', muted: '不再提醒', default: '跟随版块' }

// The changes a moderation asks for, in words.
export function moderationWords(a, forumName) {
  const flag = (v, on, off) => (v === true ? on : v === false ? off : null)
  return [
    flag(a.pinned, '置顶', '取消置顶'),
    flag(a.pinned_globally, '全站置顶', '取消全站置顶'),
    flag(a.featured, '加精', '取消加精'),
    a.forum_id ? `移到「${forumName(a.forum_id)}」` : null,
    flag(a.closed, '关闭回复', '重新开放回复'),
    flag(a.archived, '归档', '取消归档'),
    flag(a.hidden, '隐藏', '取消隐藏'),
    flag(a.locked, '锁定', '解除锁定'),
  ].filter(Boolean)
}

export function watchWords(level) {
  return watchLevels[level] ?? level ?? ''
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
