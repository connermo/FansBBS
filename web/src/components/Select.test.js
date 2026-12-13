import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/svelte'
import { tick } from 'svelte'
import Select from './Select.svelte'

const options = [
  { value: 'a', label: '甲' },
  { value: 'b', label: '乙' },
  { value: 'c', label: '丙' },
]

async function open(props) {
  const onchange = vi.fn()
  render(Select, { options, label: '版块', onchange, ...props })
  const trigger = screen.getByRole('button', { name: /版块/ })
  await fireEvent.click(trigger)
  await tick()
  return { trigger, onchange }
}

describe('Select', () => {
  it('shows the label of the current value, or the placeholder', () => {
    render(Select, { options, value: 'b', label: '版块' })
    expect(screen.getByRole('button', { name: '版块：乙' })).toBeTruthy()
    render(Select, { options, value: 'zzz', label: '角色', placeholder: '请选择' })
    expect(screen.getByRole('button', { name: '角色：请选择' })).toBeTruthy()
  })

  it('opens on the current option and reports a new choice', async () => {
    const { trigger, onchange } = await open({ value: 'b' })
    expect(trigger.getAttribute('aria-expanded')).toBe('true')
    const current = screen.getByRole('option', { name: '乙' })
    expect(current.getAttribute('aria-selected')).toBe('true')
    expect(document.activeElement).toBe(current)

    await fireEvent.click(screen.getByRole('option', { name: '丙' }))
    expect(onchange).toHaveBeenCalledWith('c')
    expect(screen.queryByRole('listbox')).toBeNull()
    expect(trigger.textContent).toContain('丙')
    expect(document.activeElement).toBe(trigger)
  })

  it('says nothing when the same option is chosen again', async () => {
    const { onchange } = await open({ value: 'b' })
    await fireEvent.click(screen.getByRole('option', { name: '乙' }))
    expect(onchange).not.toHaveBeenCalled()
    expect(screen.queryByRole('listbox')).toBeNull()
  })

  it('moves with the arrow, Home and End keys, wrapping round', async () => {
    await open({ value: 'a' })
    const list = screen.getByRole('listbox')
    const focused = () => document.activeElement.textContent.trim()
    await fireEvent.keyDown(list, { key: 'ArrowDown' })
    expect(focused()).toBe('乙')
    await fireEvent.keyDown(list, { key: 'End' })
    expect(focused()).toBe('丙')
    await fireEvent.keyDown(list, { key: 'ArrowDown' })
    expect(focused()).toBe('甲')
    await fireEvent.keyDown(list, { key: 'ArrowUp' })
    expect(focused()).toBe('丙')
    await fireEvent.keyDown(list, { key: 'Home' })
    expect(focused()).toBe('甲')
  })

  it('closes on Escape without letting the key reach a dialog around it', async () => {
    const { trigger, onchange } = await open({ value: 'a' })
    const outer = vi.fn()
    document.body.addEventListener('keydown', outer)
    await fireEvent.keyDown(screen.getByRole('listbox'), { key: 'Escape' })
    document.body.removeEventListener('keydown', outer)
    expect(screen.queryByRole('listbox')).toBeNull()
    expect(outer).not.toHaveBeenCalled()
    expect(onchange).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(trigger)
  })

  it('closes when something else is pressed', async () => {
    await open({ value: 'a' })
    await fireEvent.pointerDown(document.body)
    expect(screen.queryByRole('listbox')).toBeNull()
  })

  it('as a menu of actions, reports the choice and keeps nothing selected', async () => {
    const { trigger, onchange } = await open({ action: true, placeholder: '禁言…' })
    await fireEvent.click(screen.getByRole('menuitem', { name: '乙' }))
    expect(onchange).toHaveBeenCalledWith('b')
    expect(trigger.textContent).toContain('禁言…')
  })

  it('does not open while disabled', async () => {
    await open({ value: 'a', disabled: true })
    expect(screen.queryByRole('listbox')).toBeNull()
  })
})

it('opens from the keyboard and skips disabled choices', async () => {
 render(Select,{label:'选择',options:[{value:'a',label:'甲'},{value:'b',label:'乙',disabled:true},{value:'c',label:'丙'}]})
 const trigger=screen.getByRole('button',{name:/选择/})
 trigger.focus()
 await fireEvent.keyDown(trigger,{key:'ArrowUp'})
 await tick()
 expect(document.activeElement).toBe(screen.getByRole('option',{name:'丙'}))
 await fireEvent.keyDown(document.activeElement,{key:'ArrowUp'})
 expect(document.activeElement).toBe(screen.getByRole('option',{name:'甲'}))
 await fireEvent.keyDown(document.activeElement,{key:'Escape'})
 expect(document.activeElement).toBe(trigger)
 expect(screen.queryByRole('listbox')).toBeNull()
})

it('exposes commands as a menu and releases global listeners when closed',async()=>{
 const add=vi.spyOn(window,'addEventListener'), remove=vi.spyOn(window,'removeEventListener')
 render(Select,{label:'操作',action:true,options})
 expect(add.mock.calls.filter(([name])=>name==='scroll')).toHaveLength(0)
 const trigger=screen.getByRole('button',{name:/操作/})
 await fireEvent.click(trigger)
 expect(screen.getByRole('menu').id).toBe(trigger.getAttribute('aria-controls'))
 expect(screen.getAllByRole('menuitem')).toHaveLength(3)
 await fireEvent.keyDown(screen.getByRole('menu'),{key:'Escape'})
 expect(remove.mock.calls.some(([name,,capture])=>name==='scroll' && capture===true)).toBe(true)
})

it('can show the resolved language while keeping the automatic preference selected', async () => {
  render(Select, {
    label: '语言 / Language',
    value: 'auto',
    options: [{ value: 'auto', label: '跟随浏览器' }, { value: 'en', label: 'English' }],
    triggerLabel: 'English',
  })
  const trigger = screen.getByRole('button', { name: '语言 / Language：English' })
  expect(trigger.textContent.trim()).toBe('English')
  await fireEvent.click(trigger)
  expect(screen.getByRole('option', { name: '跟随浏览器' }).getAttribute('aria-selected')).toBe('true')
})
