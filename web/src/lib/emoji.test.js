import { describe, expect, it } from 'vitest'
import full from 'emojibase-data/zh/data.json'
import messages from 'emojibase-data/zh/messages.json'
import github from 'emojibase-data/en/shortcodes/github.json'
import { pack } from './emojipack.js'
import { search, unpack } from './emoji.js'

const data = unpack(pack(full, messages, github), 99)

describe('emoji', () => {
  it('groups them, without the parts emoji are made of', () => {
    expect(data.groups.map((g) => g.name)).toContain('笑脸与情感')
    expect(data.groups.some((g) => g.key === 'component')).toBe(false)
    expect(data.groups[0].items[0].char).toBe('😀')
  })

  it('leaves out those newer than the system can draw', () => {
    const old = unpack(pack(full, messages, github), 13)
    expect(old.all.some((e) => e.char === '🫠')).toBe(false)
    expect(old.all.some((e) => e.char === '🥲')).toBe(true)
  })

  it('finds them by shortcode, name and Chinese word', () => {
    expect(search(data.all, 'thumbsup')[0].char).toBe('👍')
    expect(search(data.all, ':+1')[0].char).toBe('👍')
    expect(search(data.all, '猫').map((e) => e.char)).toContain('🐱')
    expect(search(data.all, '笑').length).toBeGreaterThan(3)
    expect(search(data.all, '')).toEqual([])
  })
})
