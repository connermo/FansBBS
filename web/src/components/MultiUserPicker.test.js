import { describe,it,expect,vi,beforeEach } from 'vitest'
import { render,screen,fireEvent,waitFor } from '@testing-library/svelte'
import MultiUserPicker from './MultiUserPicker.svelte'
import { api } from '../lib/api.js'
vi.mock('../lib/api.js',()=>({api:vi.fn()}))
const alice={id:1,username:'alice',display_name:'小林',avatar_url:'/media/alice.png'}
const bob={id:2,username:'bob',display_name:'小王',avatar_url:'/media/bob.png'}
beforeEach(()=>{api.mockReset()})
describe('multiple assignees',()=>{
 it('adds different users with avatars, prevents duplicates and removes one at a time',async()=>{
  api.mockImplementation((_m,_p,{query})=>Promise.resolve({items:[alice,bob].filter((u)=>u.username.includes(query.q))}))
  const {container}=render(MultiUserPicker)
  const input=screen.getByRole('combobox',{name:'负责人'})
  for(const name of ['alice','bob','alice']) {
   await fireEvent.input(input,{target:{value:name}})
   await fireEvent.keyDown(input,{key:'Enter'})
   await waitFor(()=>expect(input.value).toBe(''))
  }
  expect(container.querySelectorAll('.selected-users li')).toHaveLength(2)
  expect(container.querySelectorAll('.selected-users img')).toHaveLength(2)
  await fireEvent.click(screen.getByRole('button',{name:'移除负责人 @alice'}))
  expect(container.querySelectorAll('.selected-users li')).toHaveLength(1)
  expect(screen.getByText('@bob')).toBeTruthy()
  expect(screen.queryByText('@alice')).toBeNull()
 })
 it('keeps a removed legacy draft user removed when profile resolution finishes late',async()=>{
  let finish
  api.mockImplementation(()=>new Promise(r=>finish=r))
  render(MultiUserPicker,{value:[{username:'alice'},bob]})
  await waitFor(()=>expect(finish).toBeTypeOf('function'))
  await fireEvent.click(screen.getByRole('button',{name:'移除负责人 @alice'}))
  finish({items:[alice]})
  await waitFor(()=>expect(screen.queryByText('@alice')).toBeNull())
  expect(screen.getByText('@bob')).toBeTruthy()
 })
 it('requires an existing user instead of adding an unresolved name',async()=>{
  api.mockResolvedValue({items:[]})
  const {container}=render(MultiUserPicker)
  await fireEvent.input(screen.getByRole('combobox'),{target:{value:'unknown'}})
  await fireEvent.keyDown(screen.getByRole('combobox'),{key:'Enter'})
  expect(await screen.findByRole('alert')).toHaveProperty('textContent','未找到该用户，请从搜索结果中选择')
  expect(container.querySelector('.selected-users')).toBeNull()
 })
})
