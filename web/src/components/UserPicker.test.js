import { describe,it,expect,vi,beforeEach } from 'vitest'
import { render,screen,fireEvent,waitFor } from '@testing-library/svelte'
import { tick } from 'svelte'
import UserPicker from './UserPicker.svelte'
import { api } from '../lib/api.js'
vi.mock('../lib/api.js',()=>({api:vi.fn()}))
const alice={id:1,username:'alice',display_name:'小林',avatar_url:'/media/alice.png'}
const bob={id:2,username:'bob',display_name:'小王',avatar_url:'/media/bob.png'}
beforeEach(()=>{api.mockReset()})
describe('selected assignee preview',()=>{
 it('resolves a typed username to a member avatar and lets it be changed',async()=>{
  api.mockResolvedValue({items:[alice]})
  const {container}=render(UserPicker,{label:'负责人',clear:false,showSelected:true})
  await fireEvent.input(screen.getByRole('combobox'),{target:{value:'alice'}})
  await screen.findByText('@alice')
  expect(container.querySelector('.selected-user img').getAttribute('src')).toBe('/media/alice.png')
  await fireEvent.click(screen.getByRole('button',{name:'更换负责人'}))
  expect(screen.getByRole('combobox').value).toBe('')
  expect(document.activeElement).toBe(screen.getByRole('combobox'))
 })
 it('resolves a saved assignee when an editor opens',async()=>{
  api.mockResolvedValue({items:[alice]})
  render(UserPicker,{value:'alice',label:'负责人',clear:false,showSelected:true})
  await screen.findByText('@alice')
  expect(screen.getByText('小林')).toBeTruthy()
 })
 it('does not restore an old avatar if an earlier request arrives late',async()=>{
  let finishAlice
  api.mockImplementation((_m,_p,{query}={})=>query?.q==='alice'?new Promise(r=>finishAlice=r):Promise.resolve({items:[bob]}))
  render(UserPicker,{label:'负责人',clear:false,showSelected:true})
  await fireEvent.input(screen.getByRole('combobox'),{target:{value:'alice'}})
  await waitFor(()=>expect(finishAlice).toBeTypeOf('function'))
  await fireEvent.input(screen.getByRole('combobox'),{target:{value:'bob'}})
  await screen.findByText('@bob')
  finishAlice({items:[alice]});await tick();await tick()
  expect(screen.queryByText('@alice')).toBeNull()
  expect(screen.getByText('@bob')).toBeTruthy()
 })
})
