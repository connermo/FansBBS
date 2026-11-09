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
export const todoLabels = { pending: '待接收', active: '进行中', review: '待验收', done: '已完成', rejected: '已拒绝', cancelled: '已取消' }
export const todoActions = { comment: '回复', opinion_migrated: '历史处理意见迁移', created: '派发任务', auto_accept: 'Agent 自动接收', accept: '接收任务', reject: '拒绝任务', submit: '提交成果', approve: '验收通过', return: '退回补充', cancel: '取消任务', edit: '修改任务' }
for (const status of Object.keys(todoLabels)) todoActions[`status_${status}`] = '版主更新状态'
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

export function mergeTodoDescription(body = '', requirements = '') {
 const extra = requirements.trim()
 return !extra || body.trimEnd().endsWith(extra) ? body : `${body.trim()}\n\n## 验收要求\n\n${extra}`
}
