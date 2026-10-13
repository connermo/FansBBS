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
    await fireEvent.click(screen.getByRole('option', { name: '乙' }))
    expect(onchange).toHaveBeenCalledWith('b')
    expect(trigger.textContent).toContain('禁言…')
  })

  it('does not open while disabled', async () => {
    await open({ value: 'a', disabled: true })
    expect(screen.queryByRole('listbox')).toBeNull()
  })
})
