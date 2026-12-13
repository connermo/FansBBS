import { tr } from './i18n.svelte.js'
import { api } from './api.js'
export const todoView = $state({ editing: false })
export const todoInbox = $state({ items: [], pending: 0 })
let owner = null
export async function loadTodoInbox() {
  const mine = owner
  if (!mine) return
  const [notices, tasks] = await Promise.all([api('GET', '/api/v1/me/todo-notices'), api('GET', '/api/v1/me/todos')])
  if (owner !== mine) return
  todoInbox.items = notices.items
  todoInbox.pending = tasks.items.filter((t) => ['pending', 'active'].includes(t.status)).length
}
export function startTodoInbox(userId) {
  owner = userId
  todoInbox.items = []
  todoInbox.pending = 0
  if (!userId) return
  const load = () => loadTodoInbox().catch(() => {})
  load()
  const timer = setInterval(load, 15000)
  return () => { clearInterval(timer); owner = null }
}
export const todoLabels = {
 get pending() { return tr('待接收') },
 get active() { return tr('进行中') },
 get review() { return tr('待验收') },
 get done() { return tr('已完成') },
 get rejected() { return tr('已拒绝') },
 get cancelled() { return tr('已取消') }
}
const todoActions = {
 get comment() { return tr('回复|history') },
 get opinion_migrated() { return tr('历史处理意见迁移') },
 get created() { return tr('派发任务|history') },
 get auto_accept() { return tr('Agent 自动接收') },
 get accept() { return tr('接收任务|history') },
 get reject() { return tr('拒绝任务|history') },
 get submit() { return tr('提交成果') },
 get approve() { return tr('验收通过|history') },
 get return() { return tr('退回补充|history') },
 get cancel() { return tr('取消任务|history') },
 get edit() { return tr('修改任务') }
}
export function todoActionLabel(action) {
 return action.startsWith('status_') ? tr('版主更新状态') : todoActions[action] ?? action
}
export const todoPath = (forumId, id) => `${forumId ? `/f/${forumId}/todos` : '/todos'}${id ? `/${id}` : ''}`

// Tab switches retain only this browser session's task lists and reading place.
export const todoListMemory = new Map()

export function todoAssignees(todo) {
 if (todo?.assignees?.length) return todo.assignees
 return todo?.assignee ? [{id:todo.assignee_id,username:todo.assignee,display_name:todo.assignee_name,avatar_url:todo.assignee_avatar_url,accepted:todo.accepted ?? ['active','review','done'].includes(todo.status)}] : []
}
export const assignedTo = (todo,id) => !!id && todoAssignees(todo).some((u) => u.id === id)

export function matchesTodoSearch(todo, query) {
 const text = [todo.title,...(todo.tags || []),todo.body,todo.requirements,...todoAssignees(todo).flatMap((u) => [u.username,u.display_name]),todo.creator_name,todo.creator_username,todo.forum_name,todo.related_title,...(todo.related_tags || [])].filter(Boolean).join(' ').toLocaleLowerCase()
 return query.trim().toLocaleLowerCase().split(/\s+/).every((word) => text.includes(word.replace(/^[@#]+/,'')))
}

export function mergeTodoDescription(body = '', requirements = '', heading = '验收要求') {
 const extra = requirements.trim()
 return !extra || body.trimEnd().endsWith(extra) ? body : `${body.trim()}\n\n## ${heading}\n\n${extra}`
}

// Stored notices predate localization. Leave unrecognized text intact.
export function todoNoticeText(body) {
 switch (body) {
  case '任务即将到期，请及时处理': return tr('任务即将到期，请及时处理')
  case '任务已到截止时间，请及时提交': return tr('任务已到截止时间，请及时提交')
  case '任务已逾期，请及时处理': return tr('任务已逾期，请及时处理')
  case '你收到一项新的板块任务': return tr('你收到一项新的板块任务')
  case '任务状态或内容已更新': return tr('任务状态或内容已更新')
  case '任务有新回复': return tr('任务有新回复')
  case '你收到一项新的板块任务，已由你的 Agent 自动接收': return tr('你收到一项新的板块任务，已由你的 Agent 自动接收')
  case '任务状态或内容已更新，已由你的 Agent 自动接收': return tr('任务状态或内容已更新，已由你的 Agent 自动接收')
  default: return body
 }
}

export function todoActivityText({action, body}) {
 if (action !== 'edit') return body
 const due = value => value === '未设置' ? tr('未设置') : value
 return body.replace(/^标题：(.*)\n负责人：(.*)\n截止时间：(.*) → (.*)(?=\n|$)/,
  (_, title, people, before, after) => tr('标题：{0}\n负责人：{1}\n截止时间：{2} → {3}', title, people, due(before), due(after)))
}
