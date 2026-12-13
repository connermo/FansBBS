import { tr } from './i18n.svelte.js'

// Match both seed fields so customized labels keep their original wording.
export function displayTodoTag(tag) {
 const { name, description } = tag
 if (name === '产品研发' && description === '建设社区产品和技术能力，如功能开发、体验改进和系统重构')
  return { name: tr('产品研发|task'), description: tr('建设社区产品和技术能力，如功能开发、体验改进和系统重构') }
 if (name === '内容建设' && description === '系统性积累和维护内容，如专题知识库、新人教程和帮助文档')
  return { name: tr('内容建设|task'), description: tr('系统性积累和维护内容，如专题知识库、新人教程和帮助文档') }
 if (name === '运营项目' && description === '持续推进社区参与和增长，如创作者计划、新人引导和系列活动')
  return { name: tr('运营项目|task'), description: tr('持续推进社区参与和增长，如创作者计划、新人引导和系列活动') }
 if (name === '社区治理' && description === '建立和改进社区规则及协作机制，如版规、举报流程和贡献者机制')
  return { name: tr('社区治理|task'), description: tr('建立和改进社区规则及协作机制，如版规、举报流程和贡献者机制') }
 if (name === '基础保障' && description === '保障社区持续稳定运行，如备份恢复、性能优化、监控和安全建设')
  return { name: tr('基础保障|task'), description: tr('保障社区持续稳定运行，如备份恢复、性能优化、监控和安全建设') }
 if (name === '需要帮助' && description === '欢迎协作或提供帮助')
  return { name: tr('需要帮助|task'), description: tr('欢迎协作或提供帮助') }
 if (name === '适合新手' && description === '适合首次参与社区建设的协作任务')
  return { name: tr('适合新手|task'), description: tr('适合首次参与社区建设的协作任务') }
 if (name === '重复' && description === '已有其他待办跟踪同一事项')
  return { name: tr('重复|task'), description: tr('已有其他待办跟踪同一事项') }
 return tag
}

// Respect the same one-per-group rule that the server enforces, so selecting
// a priority hides competing priorities until that label is removed.
export function todoLabelOptions(items,groups,selected) {
 const names=new Set(selected.map((n)=>n.toLowerCase()))
 const exclusive=new Set(groups.filter((g)=>g.one_per_post).map((g)=>g.id))
 const taken=new Set(items.filter((t)=>names.has(t.name.toLowerCase()) && exclusive.has(t.group_id)).map((t)=>t.group_id))
 return items.filter((t)=>!names.has(t.name.toLowerCase()) && !taken.has(t.group_id)).map((tag) => {
  const {name,description} = displayTodoTag(tag)
  return {value:tag.name,label:`#${name}${description ? ' · '+description : ''}`}
 })
}

export function isTodoPriority(tag,groups) {
 return /^P[0-3]$/i.test(tag.name) || groups.some((g)=>g.id===tag.group_id && g.name==='待办优先级')
}
export function replaceTodoPriority(selected,items,groups,next) {
 const priorities=new Set(items.filter((t)=>isTodoPriority(t,groups)).map((t)=>t.name.toLowerCase()))
 const rest=selected.filter((name)=>!priorities.has(name.toLowerCase()))
 return next ? [...rest,next] : rest
}
