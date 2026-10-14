import { describe, expect, it } from 'vitest'
import { forumTree, unreadIn, forumLabel } from './forums.js'

const items = [
  { id: 1, name: '内核' },
  { id: 2, name: '桌面' },
  { id: 3, name: '调试', parent_id: 1 },
  { id: 4, name: '孤儿', parent_id: 99 },
  { id: 5, name: '驱动', parent_id: 1 },
]

describe('forums', () => {
  it('puts sub-forums under their parent', () => {
    expect(forumTree(items).map(({ forum, depth }) => `${depth}:${forum.id}`)).toEqual(['0:1', '1:3', '1:5', '0:2', '0:4'])
  })

  it('counts a parent with its sub-forums', () => {
    expect(unreadIn(items[0], items, { 1: 2, 3: 1, 5: 4, 2: 7 })).toBe(7)
    expect(unreadIn(items[2], items, { 1: 2, 3: 1 })).toBe(1)
  })

  it('names a sub-forum with its parent', () => {
    expect(forumLabel(items[2], items)).toBe('内核 / 调试')
    expect(forumLabel(items[1], items)).toBe('桌面')
  })
})
