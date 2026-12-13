import { language, tr } from './i18n.svelte.js'
const pad = (n) => String(n).padStart(2, '0')

export function fullTime(iso) {
  const d = new Date(iso)
  if (iso == null || iso === '' || !Number.isFinite(d.getTime())) return ''
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function relativeTime(iso) {
  if (iso == null || iso === '' || !Number.isFinite(new Date(iso).getTime())) return ''
  const seconds = (Date.now() - new Date(iso).getTime()) / 1000
  if (seconds < 60) return tr('刚刚')
  if (seconds < 3600) return tr('{0} 分钟前', Math.floor(seconds / 60))
  if (seconds < 86400) return tr('{0} 小时前', Math.floor(seconds / 3600))
  if (seconds < 86400 * 30) return tr('{0} 天前', Math.floor(seconds / 86400))
  return fullTime(iso).slice(0, 10)
}

// Chat timestamps use local calendar days, not elapsed 24-hour periods.
export const calendarDay = (d) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / 86400000

export function chatTime(iso, now = new Date()) {
  const d = new Date(iso)
  if (iso == null || iso === '' || !Number.isFinite(d.getTime())) return ''
  const clock = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const days = calendarDay(now) - calendarDay(d)
  if (days === 0) return clock
  if (days === 1) return tr('昨天 {0}', clock)
  if (language.locale === 'en') {
    const options = days > 1 && days < 7 ? { weekday: 'long' }
      : { month: 'short', day: 'numeric', year: d.getFullYear() === now.getFullYear() ? undefined : 'numeric' }
    return d.toLocaleDateString(language.locale, options) + ' ' + clock
  }
  if (days > 1 && days < 7) return `星期${'日一二三四五六'[d.getDay()]} ${clock}`
  const date = `${d.getMonth() + 1}月${d.getDate()}日`
  return `${d.getFullYear() === now.getFullYear() ? '' : d.getFullYear() + '年'}${date} ${clock}`
}

export function showChatTime(current, previous) {
  const at = new Date(current)
  if (current == null || current === '' || !Number.isFinite(at.getTime())) return false
  const before = new Date(previous)
  return previous == null || previous === '' || !Number.isFinite(before.getTime()) || at - before >= 5 * 60000 || calendarDay(at) !== calendarDay(before)
}

// Human-facing download names use the same local clock as page timestamps.
export function localStamp(now = new Date()) {
  return `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`
}
