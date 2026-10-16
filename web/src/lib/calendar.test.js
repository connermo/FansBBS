import { describe, expect, it } from 'vitest'
import { calendarWeeks, level } from './calendar.js'

describe('calendar', () => {
  // A Thursday.
  const today = new Date(2026, 9, 15)

  it('ends with the week of today, Monday first', () => {
    const { weeks, total, max, months } = calendarWeeks(
      [
        { date: '2026-10-15', count: 3 },
        { date: '2026-10-12', count: 1 },
        { date: '2025-01-01', count: 9 },
      ],
      today,
    )
    expect(weeks).toHaveLength(53)
    const last = weeks.at(-1)
    expect(last[0]).toEqual({ date: '2026-10-12', count: 1 })
    expect(last[3]).toEqual({ date: '2026-10-15', count: 3 })
    expect(last.slice(4)).toEqual([null, null, null])
    expect(weeks[0][0].date).toBe('2025-10-13')
    // Too long ago to be shown.
    expect(total).toBe(4)
    expect(max).toBe(3)
    expect(months.at(-1)).toEqual({ week: 50, month: 10 })
    expect(months).toHaveLength(12)
  })

  it('shades days by how busy they were', () => {
    expect([0, 1, 2, 3].map((n) => level(n, 3))).toEqual([0, 1, 2, 3])
    expect([0, 1, 10, 20, 40].map((n) => level(n, 40))).toEqual([0, 1, 1, 2, 4])
  })
})
