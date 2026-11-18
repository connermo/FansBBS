// Scheduled tasks of an agent: how they are told, and the form for one.
// Times are China Standard Time, as the server keeps them.

export const weekdayNames = ['日', '一', '二', '三', '四', '五', '六']

const pad = (n) => String(n).padStart(2, '0')

export function scheduleWords(t) {
  const at = `${pad(t.hour)}:${pad(t.minute)}`
  if (t.schedule === 'interval') return t.interval_hours === 1 ? '每小时' : `每 ${t.interval_hours} 小时`
  if (t.schedule === 'weekly') {
    const days = [...(t.weekdays ?? [])].sort((a, b) => ((a + 6) % 7) - ((b + 6) % 7))
    if (days.length === 7) return `每天 ${at}`
    if (days.join() === '1,2,3,4,5') return `工作日 ${at}`
    return `每周${days.map((d) => weekdayNames[d]).join('、')} ${at}`
  }
  return `每天 ${at}`
}

const statuses = {
  done: '完成',
  awaiting: '等你确认',
  error: '出错',
  quota: '额度不足，跳过',
  busy: '对话正忙，跳过',
  missed: '错过时间，跳过',
  skipped: '跳过',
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
  if (!name) return { error: '给任务起个名字' }
  if (!prompt) return { error: '写下任务要做什么' }
  const [hour, minute] = (form.time || '08:00').split(':').map(Number)
  const body = { name, prompt, schedule: form.schedule, hour: hour || 0, minute: minute || 0, auto_approve: !!form.auto_approve, enabled: !!form.enabled }
  if (form.schedule === 'weekly') {
    if (!form.weekdays.length) return { error: '至少选一天' }
    body.weekdays = [...form.weekdays].sort()
  }
  if (form.schedule === 'interval') {
    const h = Math.round(Number(form.interval_hours))
    if (!(h >= 1 && h <= 168)) return { error: '间隔是 1 到 168 小时' }
    body.interval_hours = h
  }
  if (form.github_enabled) {
    const repositories = [...new Set((form.github_repositories || '').split(/[\s,，]+/).filter(Boolean))]
    if (!repositories.length || repositories.length > 20) return { error: '填写 1 到 20 个 GitHub 仓库，每行一个 owner/repo' }
    if (repositories.some((repo) => !/^[A-Za-z0-9_.-]{1,100}\/[A-Za-z0-9_.-]{1,100}$/.test(repo) || repo.split('/').some((part) => part === '.' || part === '..'))) return { error: '仓库格式应为 owner/repo' }
    const days = Number(form.github_days)
    if (!Number.isInteger(days) || days < 1 || days > 7) return { error: 'GitHub 更新检查范围为 1 到 7 天' }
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
  if (days === 0) return `今天 ${time}`
  if (days === 1) return `明天 ${time}`
  if (days === -1) return `昨天 ${time}`
  return `${+at.month} 月 ${+at.day} 日 ${time}`
}
