import { it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/svelte'
import TagManagement from './TagManagement.svelte'

vi.mock('../lib/api.js', () => ({ api: vi.fn(async (method, path) => ({
 items: [{id:1, name:path === '/api/v1/todo-labels' ? '运营项目' : '社区动态', description:'', post_count:2, todo_count:1}],
 groups: [],
})) }))

it('keeps post and todo catalogues separate when switching management tabs', async () => {
 render(TagManagement)
 expect(await screen.findByText('#社区动态')).toBeTruthy()
 expect(screen.queryByText('#运营项目')).toBeNull()
 await fireEvent.click(screen.getByRole('tab', {name:'待办标签'}))
 expect(await screen.findByText('#运营项目')).toBeTruthy()
 expect(screen.queryByText('#社区动态')).toBeNull()
 expect(screen.getByText('待办数')).toBeTruthy()
 await fireEvent.click(screen.getByRole('tab', {name:'帖子标签'}))
 expect(await screen.findByText('#社区动态')).toBeTruthy()
 expect(screen.queryByText('#运营项目')).toBeNull()
})
