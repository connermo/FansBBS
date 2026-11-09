import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/svelte'
import TodoAssigneeAvatar from './TodoAssigneeAvatar.svelte'

const todo = { status: 'pending', accepted: false, assignee_id: 7, assignee: 'member', assignee_name: '小林', assignee_avatar_url: '/media/avatar.png' }
describe('todo assignee avatar', () => {
  it('shows the waiting illustration before acceptance', () => {
    const { container } = render(TodoAssigneeAvatar, { todo })
    expect(screen.getByRole('img', { name: '等待接单' })).toBeTruthy()
    expect(container.querySelector('img')).toBeNull()
  })
  it('uses the accepting member’s uploaded avatar', () => {
    const { container } = render(TodoAssigneeAvatar, { todo: { ...todo, status: 'active', accepted: true } })
    expect(container.querySelector('img').getAttribute('src')).toBe('/media/avatar.png')
    expect(screen.queryByRole('img', { name: '等待接单' })).toBeNull()
  })
  it('keeps the member avatar if an accepted task is later cancelled', () => {
    const { container } = render(TodoAssigneeAvatar, { todo: { ...todo, status: 'cancelled', accepted: true } })
    expect(container.querySelector('img')).toBeTruthy()
  })
})

it('shows the second assignee when that member accepts first', () => {
 const {container}=render(TodoAssigneeAvatar,{todo:{...todo,status:'active',accepted:true,assignees:[{id:7,username:'first',accepted:false},{id:8,username:'second',accepted:true,avatar_url:'/media/second.png'}]}})
 expect(container.querySelector('img').getAttribute('src')).toBe('/media/second.png')
})
