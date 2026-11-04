import { beforeEach, afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/svelte'
import AgentMemory from './AgentMemory.svelte'
import { api } from '../lib/api.js'
vi.mock('../lib/api.js', async (original) => ({ ...await original(), api: vi.fn() }))
let memory
beforeEach(() => {
  memory = { enabled: true, revision: 0, items: [] }
  api.mockReset().mockImplementation(async (method, path, options) => {
    if (method === 'PATCH') {
      const b = options.body
      expect(b.revision).toBe(memory.revision)
      if (b.action === 'save') memory.items = [{ id: b.id || 'saved', kind: b.kind, text: b.text, manual: true }]
      if (b.action === 'toggle') memory.enabled = b.enabled
      if (b.action === 'clear') memory.items = []
      memory.revision++
    }
    return structuredClone(memory)
  })
})
afterEach(cleanup)
it('adds and edits a memory, disables recall, and confirms clearing', async () => {
  render(AgentMemory, { agentId: 7 })
  const input = await screen.findByLabelText('记忆内容')
  await fireEvent.input(input, { target: { value: '我偏好简洁回答' } })
  await fireEvent.click(screen.getByRole('button', { name: '保存记忆' }))
  await screen.findByText('我偏好简洁回答')
  await fireEvent.click(screen.getByRole('button', { name: '编辑', exact: true }))
  await fireEvent.input(input, { target: { value: '我偏好详细回答' } })
  await fireEvent.click(screen.getByRole('button', { name: '保存记忆' }))
  await screen.findByText('我偏好详细回答')
  await fireEvent.click(screen.getByRole('switch'))
  await waitFor(() => expect(screen.getByRole('switch').getAttribute('aria-checked')).toBe('false'))
  await fireEvent.click(screen.getByRole('button', { name: '清空所有记忆' }))
  expect(memory.items).toHaveLength(1)
  await fireEvent.click(screen.getByRole('button', { name: '确认清空' }))
  await screen.findByText('暂无长期记忆')
  expect(api.mock.calls.every(([, path]) => path === '/api/v1/agents/7/memory')).toBe(true)
})
