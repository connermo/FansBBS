import {describe,it,expect} from 'vitest'
import {matchesTodoSearch,mergeTodoDescription} from './todos.svelte.js'
const todo={title:'资料整理',body:'阅读内核文档',requirements:'至少三篇摘要',assignee:'kernel_user',assignee_name:'小林',creator_name:'版主张三',creator_username:'moderator',forum_name:'社区协作',related_title:'Linux 周报',related_tags:['内核','linux']}
describe('todo search',()=>{
 it.each(['小林','@kernel_user','张三','moderator','内核文档','三篇摘要','#linux','Linux 周报','小林 摘要'])('finds related fields for %s',(q)=>expect(matchesTodoSearch(todo,q)).toBe(true))
 it('requires every search term',()=>expect(matchesTodoSearch(todo,'小林 不存在')).toBe(false))
})

describe('legacy acceptance requirements',()=>{
 it('keeps them in the description and avoids duplicating them',()=>{
  const merged=mergeTodoDescription('任务说明','必须提供链接')
  expect(merged).toBe('任务说明\n\n## 验收要求\n\n必须提供链接')
  expect(mergeTodoDescription(merged,'必须提供链接')).toBe(merged)
 })
})

it('searches every assigned member’s username and display name',()=>{
 const shared={...todo,assignees:[{id:1,username:'alice',display_name:'小李'},{id:2,username:'bob',display_name:'小王'}]}
 expect(matchesTodoSearch(shared,'@bob 小王')).toBe(true)
})
