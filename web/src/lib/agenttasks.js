import { tr } from './i18n.svelte.js'
// Scheduled tasks of an agent: how they are told, and the form for one.
// Times are China Standard Time, as the server keeps them.

export const weekdayNames = () => [tr('日'), tr('一'), tr('二'), tr('三'), tr('四'), tr('五'), tr('六')]

const pad = (n) => String(n).padStart(2, '0')

export function scheduleWords(t) {
  const at = `${pad(t.hour)}:${pad(t.minute)}`
  if (t.schedule === 'interval') return t.interval_hours === 1 ? tr('每小时') : tr('每 {0} 小时', t.interval_hours)
  if (t.schedule === 'weekly') {
    const days = [...(t.weekdays ?? [])].sort((a, b) => ((a + 6) % 7) - ((b + 6) % 7))
    if (days.length === 7) return tr('每天 {0}', at)
    if (days.join() === '1,2,3,4,5') return tr('工作日 {0}', at)
    return tr('每周{0} {1}', days.map((d) => weekdayNames()[d]).join(tr('、|list')), at)
  }
  return tr('每天 {0}', at)
}

const statuses = {
  get done() { return tr('完成') },
  get awaiting() { return tr('等你确认') },
  get error() { return tr('出错') },
  get quota() { return tr('额度不足，跳过') },
  get busy() { return tr('对话正忙，跳过') },
  get missed() { return tr('错过时间，跳过') },
  get skipped() { return tr('跳过') },
}

export function statusWords(status) {
  return statuses[status] ?? ''
}

// How many times a day the task runs at most, as the server counts it.
export function runsDaily(t) {
  if (t.schedule !== 'interval') return 1
  const h = Math.max(1, Number(t.interval_hours) || 1)
  return Math.ceil(24 / h)
}

export function blankTask() {
  return { name: '', prompt: '', schedule: 'daily', time: '08:00', weekdays: [1], interval_hours: 6, auto_approve: false, enabled: true, github_enabled: false, github_configured: false, github_repositories: '', github_days: 3 }
}

// The form for a task as it is.
export function taskForm(t) {
  return {
    name: t.name,
    prompt: t.prompt,
    schedule: t.schedule,
    time: `${pad(t.hour)}:${pad(t.minute)}`,
    weekdays: [...(t.weekdays?.length ? t.weekdays : [1])],
    interval_hours: t.schedule === 'interval' ? t.interval_hours : 6,
    auto_approve: t.auto_approve,
    enabled: t.enabled,
    github_enabled: !!t.github_updates?.repositories?.length,
    github_configured: !!t.github_updates,
    github_repositories: (t.github_updates?.repositories || []).join('\n'),
    github_days: t.github_updates?.days || 3,
  }
}

// What the form sends, or a reason it cannot.
export function taskBody(form) {
  const name = form.name.trim()
  const prompt = form.prompt.trim()
  if (!name) return { error: tr('给任务起个名字') }
  if (!prompt) return { error: tr('写下任务要做什么') }
  const [hour, minute] = (form.time || '08:00').split(':').map(Number)
  const body = { name, prompt, schedule: form.schedule, hour: hour || 0, minute: minute || 0, auto_approve: !!form.auto_approve, enabled: !!form.enabled }
  if (form.schedule === 'weekly') {
    if (!form.weekdays.length) return { error: tr('至少选一天') }
    body.weekdays = [...form.weekdays].sort()
  }
  if (form.schedule === 'interval') {
    const h = Math.round(Number(form.interval_hours))
    if (!(h >= 1 && h <= 168)) return { error: tr('间隔是 1 到 168 小时') }
    body.interval_hours = h
  }
  if (form.github_enabled) {
    const repositories = [...new Set((form.github_repositories || '').split(/[\s,，]+/).filter(Boolean))]
    if (!repositories.length || repositories.length > 20) return { error: tr('填写 1 到 20 个 GitHub 仓库，每行一个 owner/repo') }
    if (repositories.some((repo) => !/^[A-Za-z0-9_.-]{1,100}\/[A-Za-z0-9_.-]{1,100}$/.test(repo) || repo.split('/').some((part) => part === '.' || part === '..'))) return { error: tr('仓库格式应为 owner/repo') }
    const days = Number(form.github_days)
    if (!Number.isInteger(days) || days < 1 || days > 7) return { error: tr('GitHub 更新检查范围为 1 到 7 天') }
    body.github_updates = { repositories, days }
  } else if (form.github_configured) {
    body.github_updates = { repositories: [] }
  }
  return { body }
}

// When a run is, in China Standard Time: today, tomorrow, or the date.
export function runTime(iso, now = new Date()) {
  const parts = (d) =>
    Object.fromEntries(
      new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Shanghai', year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
        .formatToParts(d)
        .map((p) => [p.type, p.value]),
    )
  const at = parts(new Date(iso))
  const day = (p) => Date.UTC(+p.year, +p.month - 1, +p.day)
  const days = Math.round((day(at) - day(parts(now))) / 86400000)
  const time = `${at.hour}:${at.minute}`
  if (days === 0) return tr('今天 {0}', time)
  if (days === 1) return tr('明天 {0}', time)
  if (days === -1) return tr('昨天 {0}', time)
  return tr('{0} 月 {1} 日 {2}', +at.month, +at.day, time)
}
