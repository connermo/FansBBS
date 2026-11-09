// Respect the same one-per-group rule that the server enforces, so selecting
// a priority hides competing priorities until that label is removed.
export function todoLabelOptions(items,groups,selected) {
 const names=new Set(selected.map((n)=>n.toLowerCase()))
 const exclusive=new Set(groups.filter((g)=>g.one_per_post).map((g)=>g.id))
 const taken=new Set(items.filter((t)=>names.has(t.name.toLowerCase()) && exclusive.has(t.group_id)).map((t)=>t.group_id))
 return items.filter((t)=>!names.has(t.name.toLowerCase()) && !taken.has(t.group_id)).map((t)=>({value:t.name,label:`#${t.name}${t.description ? ' · '+t.description : ''}`}))
}

export function isTodoPriority(tag,groups) {
 return /^P[0-3]$/i.test(tag.name) || groups.some((g)=>g.id===tag.group_id && g.name==='待办优先级')
}
export function replaceTodoPriority(selected,items,groups,next) {
 const priorities=new Set(items.filter((t)=>isTodoPriority(t,groups)).map((t)=>t.name.toLowerCase()))
 const rest=selected.filter((name)=>!priorities.has(name.toLowerCase()))
 return next ? [...rest,next] : rest
}
