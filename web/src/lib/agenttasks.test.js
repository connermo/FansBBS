import { describe, expect, it } from 'vitest'
import { blankTask, runTime, runsDaily, scheduleWords, statusWords, taskBody, taskForm } from './agenttasks.js'

describe('scheduleWords', () => {
  it('tells each kind of schedule', () => {
    expect(scheduleWords({ schedule: 'daily', hour: 8, minute: 5 })).toBe('每天 08:05')
    expect(scheduleWords({ schedule: 'weekly', hour: 9, minute: 30, weekdays: [5, 1] })).toBe('每周一、五 09:30')
    expect(scheduleWords({ schedule: 'weekly', hour: 9, minute: 0, weekdays: [0, 1] })).toBe('每周一、日 09:00')
    expect(scheduleWords({ schedule: 'weekly', hour: 9, minute: 0, weekdays: [1, 2, 3, 4, 5] })).toBe('工作日 09:00')
    expect(scheduleWords({ schedule: 'interval', hour: 0, minute: 0, interval_hours: 6 })).toBe('每 6 小时')
    expect(scheduleWords({ schedule: 'interval', hour: 0, minute: 0, interval_hours: 1 })).toBe('每小时')
  })
})

describe('statusWords', () => {
  it('tells how a run ended', () => {
    expect(statusWords('awaiting')).toBe('等你确认')
    expect(statusWords('')).toBe('')
  })
})

describe('runsDaily', () => {
  it('counts as the server does', () => {
    expect(runsDaily({ schedule: 'daily' })).toBe(1)
    expect(runsDaily({ schedule: 'interval', interval_hours: 5 })).toBe(5)
    expect(runsDaily({ schedule: 'interval', interval_hours: 48 })).toBe(1)
  })
})

describe('taskBody', () => {
  it('sends the form as the server takes it', () => {
    const form = { ...blankTask(), name: ' 早报 ', prompt: '发 AI 新闻', time: '07:45' }
    expect(taskBody(form).body).toEqual({ name: '早报', prompt: '发 AI 新闻', schedule: 'daily', hour: 7, minute: 45, auto_approve: false, enabled: true })
    expect(taskBody({ ...form, schedule: 'weekly', weekdays: [5, 1] }).body.weekdays).toEqual([1, 5])
    expect(taskBody({ ...form, schedule: 'interval', interval_hours: '12' }).body.interval_hours).toBe(12)
  })

  it('says what is missing', () => {
    expect(taskBody(blankTask()).error).toBe('给任务起个名字')
    expect(taskBody({ ...blankTask(), name: 'a', prompt: 'b', schedule: 'weekly', weekdays: [] }).error).toBe('至少选一天')
    expect(taskBody({ ...blankTask(), name: 'a', prompt: 'b', schedule: 'interval', interval_hours: 0 }).error).toBe('间隔是 1 到 168 小时')
  })

  it('fills the form from a task and back', () => {
    const t = { name: '周报', prompt: '汇总', schedule: 'weekly', hour: 18, minute: 0, weekdays: [5], interval_hours: 24, auto_approve: true, enabled: false }
    expect(taskBody(taskForm(t)).body).toEqual({ name: '周报', prompt: '汇总', schedule: 'weekly', hour: 18, minute: 0, weekdays: [5], auto_approve: true, enabled: false })
  })
})

describe('runTime', () => {
  it('tells the day in China', () => {
    const now = new Date('2026-10-28T10:00:00+08:00')
    expect(runTime('2026-10-28T20:30:00+08:00', now)).toBe('今天 20:30')
    expect(runTime('2026-10-29T00:05:00+08:00', now)).toBe('明天 00:05')
    expect(runTime('2026-10-27T23:00:00+08:00', now)).toBe('昨天 23:00')
    expect(runTime('2026-11-02T09:30:00+08:00', now)).toBe('11 月 2 日 09:30')
  })
})

it('preserves, edits and disables GitHub collection through the task form', () => {
  const task = { name: '更新', prompt: '总结', schedule: 'daily', hour: 10, minute: 0, enabled: true, github_updates: { repositories: ['openai/codex', 'ollama/ollama'], days: 3 } }
  const form = taskForm(task)
  expect(taskBody(form).body.github_updates).toEqual(task.github_updates)
  expect(taskBody({ ...form, github_enabled: false }).body.github_updates).toEqual({ repositories: [] })
  expect(taskBody({ ...form, github_repositories: 'openai/codex\nopenai/codex' }).body.github_updates.repositories).toEqual(['openai/codex'])
  expect(taskBody({ ...form, github_repositories: 'https://github.com/openai/codex' }).error).toBeTruthy()
  expect(taskBody({ ...form, github_repositories: '../repos' }).error).toBeTruthy()
})
