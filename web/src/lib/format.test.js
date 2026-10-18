import { describe, expect, it } from 'vitest'
import { formatBytes } from './format.js'

describe('formatBytes', () => {
  it('reads as KB, MB or GB', () => {
    expect(formatBytes(196620)).toBe('193 KB')
    expect(formatBytes(2895476)).toBe('2.8 MB')
    expect(formatBytes(3 * 2 ** 30)).toBe('3.0 GB')
  })
})
