import {it,expect} from 'vitest'
import {todoLabelOptions} from './todo-labels.js'
it('allows one priority and keeps other label groups available',()=>{
 const items=[{id:1,name:'Bug',description:'缺陷',group_id:1},{id:2,name:'P0',group_id:2},{id:3,name:'P1',group_id:2},{id:4,name:'文档',group_id:1}]
 const groups=[{id:1,one_per_post:false},{id:2,one_per_post:true}]
 expect(todoLabelOptions(items,groups,['Bug','P0']).map((t)=>t.value)).toEqual(['文档'])
 expect(todoLabelOptions(items,groups,['bug']).map((t)=>t.value)).toEqual(['P0','P1','文档'])
 expect(todoLabelOptions(items,groups,[])[0].label).toBe('#Bug · 缺陷')
})

import {isTodoPriority,replaceTodoPriority} from './todo-labels.js'
it('splits priority from categories and replaces or clears it without removing categories',()=>{
 const groups=[{id:1,name:'待办类型'},{id:2,name:'待办优先级'}]
 const items=[{name:'Bug',group_id:1},{name:'P0',group_id:2},{name:'P1',group_id:2}]
 expect(isTodoPriority(items[0],groups)).toBe(false)
 expect(isTodoPriority(items[1],groups)).toBe(true)
 expect(replaceTodoPriority(['Bug','P0'],items,groups,'P1')).toEqual(['Bug','P1'])
 expect(replaceTodoPriority(['Bug','P1'],items,groups,'')).toEqual(['Bug'])
})
