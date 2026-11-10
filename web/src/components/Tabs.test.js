import { it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/svelte'
import Tabs from './Tabs.svelte'
import FieldExample from './test-fixtures/FieldExample.svelte'

it('uses one tab stop, skips disabled items, wraps and activates with the keyboard', async () => {
 const onchange = vi.fn()
 render(Tabs, {label:'内容', value:'a', onchange, items:[{value:'a',label:'帖子'},{value:'b',label:'不可选',disabled:true},{value:'c',label:'待办'}]})
 const first=screen.getByRole('tab',{name:'帖子'}), last=screen.getByRole('tab',{name:'待办'})
 first.focus()
 expect(first.tabIndex).toBe(0)
 expect(last.tabIndex).toBe(-1)
 await fireEvent.keyDown(first,{key:'ArrowRight'})
 expect(document.activeElement).toBe(last)
 expect(last.getAttribute('aria-selected')).toBe('true')
 expect(onchange).toHaveBeenLastCalledWith('c')
 await fireEvent.keyDown(last,{key:'ArrowRight'})
 expect(document.activeElement).toBe(first)
 await fireEvent.keyDown(first,{key:'End'})
 expect(document.activeElement).toBe(last)
 await fireEvent.keyDown(last,{key:'Home'})
 expect(document.activeElement).toBe(first)
})

it('supports boolean values without submitting the enclosing form',async()=>{
 const onchange=vi.fn()
 render(Tabs,{label:'预览',value:false,onchange,items:[{value:false,label:'编写'},{value:true,label:'预览'}]})
 const preview=screen.getByRole('tab',{name:'预览'})
 expect(preview.getAttribute('type')).toBe('button')
 await fireEvent.click(preview)
 expect(onchange).toHaveBeenCalledWith(true)
 expect(preview.getAttribute('aria-selected')).toBe('true')
})

it('associates labels, hints and validation errors with the native control', async()=>{
 const {rerender}=render(FieldExample)
 const input=screen.getByRole('textbox', {name:'名称'})
 const hint=document.getElementById(input.getAttribute('aria-describedby'))
 expect(hint.textContent).toBe('请输入名称')
 expect(input.getAttribute('aria-invalid')).toBeNull()
 await rerender({error:'名称不能为空'})
 expect(input.getAttribute('aria-invalid')).toBe('true')
 expect(screen.getByRole('alert').id).toBe(input.getAttribute('aria-describedby'))
})
