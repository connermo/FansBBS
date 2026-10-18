import { createHash } from 'node:crypto'
import { describe, expect, it } from 'vitest'
import { sha256, solve, zeroBits } from './pow.js'

const hex = (h) => [...h].map((word) => word.toString(16).padStart(8, '0')).join('')
const node = (text) => createHash('sha256').update(text).digest('hex')

describe('sha256', () => {
  it('matches the standard one, across block boundaries', () => {
    for (const text of ['', 'abc', 'a'.repeat(55), 'a'.repeat(56), 'a'.repeat(64), 'x'.repeat(200), '挑战:12345']) {
      expect(hex(sha256(new TextEncoder().encode(text)))).toBe(node(text))
    }
  })

  it('counts leading zero bits', () => {
    expect(zeroBits([0, 0x00ffffff])).toBe(40)
    expect(zeroBits([0x80000000])).toBe(0)
  })
})

describe('solve', () => {
  it('finds the least number whose hash starts with the zero bits asked', async () => {
    const challenge = 'eyJuIjoiYWJjIn0.c2ln'
    const found = await solve(challenge, 12)
    const leading = (n) => {
      const digest = createHash('sha256').update(`${challenge}:${n}`).digest()
      let bits = 0
      for (const byte of digest) {
        if (byte) return bits + Math.clz32(byte) - 24
        bits += 8
      }
      return bits
    }
    expect(leading(found)).toBeGreaterThanOrEqual(12)
    for (let n = 0; n < Number(found); n++) expect(leading(n)).toBeLessThan(12)
  })

  it('stops when aborted', async () => {
    const stop = new AbortController()
    stop.abort()
    await expect(solve('x', 64, stop.signal)).rejects.toThrow('aborted')
  })
})
