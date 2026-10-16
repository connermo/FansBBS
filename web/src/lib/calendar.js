// A year of days as a grid of weeks, as on a profile: a column for each
// week, Monday at the top, the last column ending today.

function dayString(d) {
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

// calendarWeeks lays out days, [{ date, count }] with dates YYYY-MM-DD,
// over the weeks up to today's: { weeks: [[{ date, count } | null]],
// months: [{ week, month }], total, max }. Days after today are null.
export function calendarWeeks(days, today = new Date(), weekCount = 53) {
  const counts = new Map(days.map((d) => [d.date, d.count]))
  const end = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  // Monday of the first week shown.
  const start = new Date(end)
  start.setDate(end.getDate() - ((end.getDay() + 6) % 7) - (weekCount - 1) * 7)
  const weeks = []
  const months = []
  let total = 0
  let max = 0
  for (let w = 0; w < weekCount; w++) {
    const week = []
    for (let d = 0; d < 7; d++) {
      const day = new Date(start)
      day.setDate(start.getDate() + w * 7 + d)
      if (day > end) {
        week.push(null)
        continue
      }
      const date = dayString(day)
      const count = counts.get(date) ?? 0
      total += count
      max = Math.max(max, count)
      week.push({ date, count })
      // A month is named over the week its first day falls in.
      if (day.getDate() === 1) months.push({ week: w, month: day.getMonth() + 1 })
    }
    weeks.push(week)
  }
  return { weeks, months, total, max }
}

// level is how dark a day is drawn, 0 for nothing to 4 for the busiest.
export function level(count, max) {
  if (!count) return 0
  if (max <= 4) return Math.min(4, count)
  return Math.min(4, Math.ceil((count / max) * 4))
}
