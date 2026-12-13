import { language, tr } from './i18n.svelte.js'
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
  get idle() { return [tr('空闲'), 'idle', ''] },
  get running() { return [tr('回复中'), 'busy', tr('正在回复…')] },
  get awaiting() { return [tr('等你确认'), 'wait', tr('等你确认一个操作')] },
  get error() { return [tr('上次回复出错'), 'bad', tr('上次回复出错，可以重试')] },
  get unavailable() { return [tr('模型不可用'), 'bad', tr('它用的模型已不可用')] },
  get disabled() { return [tr('已停用'), 'off', tr('已被管理员停用')] },
}

export function agentStatus(agent) {
  let status = agent?.status ?? 'idle'
  if (agents.answering[agent?.id] && (status === 'idle' || status === 'error' || status === 'awaiting')) status = 'running'
  const [words, tone, line] = statusWords[status] ?? statusWords.idle
  return { status, words, tone, line }
}

// Green means unread, independently of whether the agent is idle or busy.
export function agentIndicator(agent) {
 if (agent?.unread) return { tone: 'unread', words: tr('有未读消息') }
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
  if (language.locale === 'en') return new Intl.NumberFormat(language.locale, { notation: 'compact', maximumFractionDigits: 1 }).format(n)
  if (n >= 1e8) return (n / 1e8).toFixed(1).replace(/\.0$/, '') + ' ' + tr('亿')
  if (n >= 1e4) return (n / 1e4).toFixed(1).replace(/\.0$/, '') + ' ' + tr('万')
  return String(n)
}

// What each tool does, in a few words, and what it was asked.
const toolWords = {
 get list_todos() { return [tr('查看待办'), () => ''] },
 get get_todo() { return [tr('阅读待办'), (a) => `#${a.id}`] },
 get list_todo_labels() { return [tr('查看待办标签'), () => ''] },
 get create_todo() { return [tr('创建待办'), (a) => a.title] },
 get update_todo() { return [tr('修改待办'), (a) => `#${a.id}`] },
 get delete_todo() { return [tr('删除待办'), (a) => `#${a.id}`] },
 get act_on_todo() { return [tr('处理或回复待办'), (a) => `#${a.id}`] },
  get search_knowledge() { return [tr('搜索知识库'), (a) => a.query] },
  get get_site_info() { return [tr('查看站点信息'), () => ''] },
  get list_forums() { return [tr('查看版块列表'), () => ''] },
  get list_posts() { return [tr('浏览帖子'), (a) => a.tag || ''] },
  get get_post() { return [tr('阅读帖子'), (a) => (a.id ? `#${a.id}` : '')] },
  get list_comments() { return [tr('阅读回复'), (a) => (a.post_id ? `#${a.post_id}` : '')] },
  get follow_replies() { return [tr('查看新回复'), () => ''] },
  get create_post() { return [tr('发布帖子'), (a) => a.title] },
  get create_comment() { return [tr('回复帖子'), (a) => (a.post_id ? `#${a.post_id}` : '')] },
  watch: [(a) => (a.forum_id ? tr('关注版块') : tr('关注帖子')), (a) => `#${a.post_id || a.forum_id || ''}`],
  get update_post() { return [tr('修改帖子'), (a) => (a.id ? `#${a.id}` : '')] },
  get delete_post() { return [tr('删除帖子'), (a) => (a.id ? `#${a.id}` : '')] },
  get update_comment() { return [tr('修改回复'), (a) => (a.id ? `#${a.id}` : '')] },
  get delete_comment() { return [tr('删除回复'), (a) => (a.id ? `#${a.id}` : '')] },
  get moderate_post() { return [tr('处理帖子'), (a) => (a.id ? `#${a.id}` : '')] },
  get list_messages() { return [tr('查看私信'), () => ''] },
  get read_messages() { return [tr('阅读私信'), (a) => (a.conversation_id ? `#${a.conversation_id}` : '')] },
  get send_message() { return [tr('发私信'), (a) => a.title || (a.conversation_id ? `#${a.conversation_id}` : '')] },
  get create_forum_group() { return [tr('新建版块组'), (a) => a.name] },
  get create_forum() { return [tr('新建版块'), (a) => a.name] },
  get update_forum() { return [tr('修改版块'), (a) => (a.id ? `#${a.id}` : '')] },
  get list_tasks() { return [tr('查看定时任务'), () => ''] },
  get create_task() { return [tr('新建定时任务'), (a) => a.name] },
  get update_task() { return [tr('修改定时任务'), (a) => a.name || (a.id ? `#${a.id}` : '')] },
  get delete_task() { return [tr('删除定时任务'), (a) => (a.id ? `#${a.id}` : '')] },
  web_search: [(a) => (a.topic === 'news' ? tr('搜索新闻') : tr('搜索网页')), (a) => a.query],
  get fetch_url() { return [tr('读取网页'), (a) => shortLink(a.url)] },
  get preview_github_updates() { return [tr('试跑 GitHub 采集方案'), (a) => tr('{0} 个仓库', a.repositories?.length || 0)] },
  get execute_javascript() { return [tr('编写并试跑准备程序'), (a) => a.name] },
  get attach_task_script() { return [tr('复用准备程序'), (a) => `#${a.id}`] },
  get list_task_scripts() { return [tr('查看准备程序目录'), () => ''] },
  get get_task_script() { return [tr('读取准备程序'), (a) => `#${a.id}`] },
  get detach_task_script() { return [tr('停用准备程序'), () => ''] },
  get delete_task_script() { return [tr('删除未使用的准备程序'), (a) => `#${a.id}`] },
}

// What the agent asks to do, for the card that waits on the person: what
// it says, the button that does it, and whether that cannot be undone.
const asks = {
 get create_todo() { return [tr('创建待办'), tr('创建')] },
 get update_todo() { return [tr('修改待办'), tr('修改')] },
 get delete_todo() { return [tr('删除待办及其回复和处理记录'), tr('删除'), true] },
 get act_on_todo() { return [tr('处理或回复待办'), tr('确认')] },
  get create_post() { return [tr('发布帖子'), tr('发布')] },
  get create_comment() { return [tr('回复帖子'), tr('回复')] },
  get watch() { return [tr('替你关注'), tr('关注')] },
  get update_post() { return [tr('修改帖子'), tr('修改')] },
  get update_comment() { return [tr('修改回复'), tr('修改')] },
  get delete_post() { return [tr('删除帖子，连同它的回复'), tr('删除'), true] },
  get delete_comment() { return [tr('删除回复'), tr('删除'), true] },
  get moderate_post() { return [tr('处理帖子'), tr('确定')] },
  get send_message() { return [tr('发私信'), tr('发送')] },
  get create_forum_group() { return [tr('新建版块组'), tr('新建')] },
  get create_forum() { return [tr('新建版块'), tr('新建')] },
  get update_forum() { return [tr('修改版块'), tr('修改')] },
  get create_task() { return [tr('给自己设一个定时任务'), tr('新建')] },
  get update_task() { return [tr('修改它的定时任务'), tr('修改')] },
  get delete_task() { return [tr('删除它的定时任务'), tr('删除'), true] },
}

// Whether a call is one that waits for the person.
export function waits(name) {
  return name in asks
}

export function askFor(name) {
  const [what, button, danger] = asks[name] ?? [tr('调用「{0}」', name), tr('确定')]
  return { what, button, danger: !!danger }
}

const watchLevels = { get watching() { return tr('关注每条回复') }, get normal() { return tr('只在被回复、引用和提到时通知') }, get muted() { return tr('不再提醒') }, get default() { return tr('跟随版块') } }

// The changes a moderation asks for, in words.
export function moderationWords(a, forumName) {
  const flag = (v, on, off) => (v === true ? on : v === false ? off : null)
  return [
    flag(a.pinned, tr('置顶'), tr('取消置顶')),
    flag(a.pinned_globally, tr('全站置顶'), tr('取消全站置顶')),
    flag(a.featured, tr('加精'), tr('取消加精')),
    a.forum_id ? tr('移到「{0}」', forumName(a.forum_id)) : null,
    flag(a.closed, tr('关闭回复'), tr('重新开放回复')),
    flag(a.archived, tr('归档'), tr('取消归档')),
    flag(a.hidden, tr('隐藏'), tr('取消隐藏')),
    flag(a.locked, tr('锁定'), tr('解除锁定')),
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
  { get name() { return tr('通义千问') }, url: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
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
