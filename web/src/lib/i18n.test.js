import { agentStatus } from './agents.svelte.js'
import { scheduleWords } from './agenttasks.js'
import { todoLabels, todoActionLabel, todoNoticeText, todoActivityText } from './todos.svelte.js'
import { verbs } from './actions.js'
import { eventNames } from './logs.js'
import { subjectLabel } from './permissions.js'
import { afterEach, expect, it } from 'vitest'
import { language, resolveLanguage, setLanguage, tr } from './i18n.svelte.js'
import { relativeTime } from './time.js'
import { palettes } from './theme.svelte.js'

afterEach(async () => {
  await setLanguage('zh-CN')
  localStorage.removeItem('fansbbs.language')
})

it('respects an explicit language and matches browser preferences in order', () => {
  expect(resolveLanguage('zh-CN', ['en'])).toBe('zh-CN')
  expect(resolveLanguage('auto', ['fr', 'en-GB', 'zh'])).toBe('en')
  expect(resolveLanguage('auto', ['zh-Hans', 'en'])).toBe('zh-CN')
  expect(resolveLanguage('invalid', ['fr'])).toBe('zh-CN')
})

it('changes labels and formatting without translating interpolated content', async () => {
  await setLanguage('en')
  expect(document.documentElement.lang).toBe('en')
  expect(localStorage.getItem('fansbbs.language')).toBe('en')
  expect(palettes[0].label).toBe('Classic green')
  expect(tr('关注')).toBe('Follow')
  expect(tr('关注|watch')).toBe('Watch')
  expect(tr('{0} 条回复', 1)).toBe('1 reply')
  expect(tr('{0} 条回复', 0)).toBe('0 replies')
  expect(tr('{0} 的主页', '首页 {0}')).toBe('首页 {0}’s profile')
  expect(tr('没有翻译|test')).toBe('没有翻译')
  expect(relativeTime(Date.now() - 60001)).toBe('1 min ago')
  await setLanguage('zh-CN')
  expect(tr('关注|watch')).toBe('关注')
  expect(palettes[0].label).toBe('经典绿')
})

it('keeps the latest choice when the earlier import finishes later', async () => {
  await Promise.all([setLanguage('en'), setLanguage('zh-CN')])
  expect(language.locale).toBe('zh-CN')
  expect(tr('登录')).toBe('登录')
})

it('reacts to language changes in admin labels and preserves group names', async () => {
  const event = eventNames.find(option => option.value === 'auth.login_succeeded')
  expect(event.label).toBe('登录成功')
  await setLanguage('en')
  expect(event.label).toBe('Signed in')
  expect(verbs['user.role']).toBe('Change role')
  expect(subjectLabel('trust:2')).toBe('Trust level 2+')
  expect(subjectLabel('group:3', [{ id: 3, name: '版主' }])).toBe('版主')
  await setLanguage('zh-CN')
  expect(verbs['user.role']).toBe('修改角色')
})

it('localizes task status and stored notices without translating replies', async () => {
  expect(todoLabels.active).toBe('进行中')
  await setLanguage('en')
  expect(todoLabels.active).toBe('In progress')
  expect(todoActionLabel('status_done')).toBe('Status updated by moderator')
  expect(todoNoticeText('任务有新回复')).toBe('New reply to a task.')
  expect(todoNoticeText('自定义')).toBe('自定义')
  const body = '标题：甲 → 乙\n负责人：@a → @b\n截止时间：未设置 → 未设置'
  expect(todoActivityText({ action: 'comment', body })).toBe(body)
  expect(todoActivityText({ action: 'edit', body })).toContain('Title: 甲 → 乙')
  expect(tr('{0} 条未读|messages', 1)).toBe('1 unread message')
  expect(tr('{0} 条未读|messages', 2)).toBe('2 unread messages')
})

it('updates agent labels and schedules even if they loaded before the language switch', async () => {
  const task = { schedule: 'weekly', weekdays: [1, 3], hour: 8, minute: 30 }
  expect(agentStatus({ status: 'idle' }).words).toBe('空闲')
  await setLanguage('en')
  expect(agentStatus({ status: 'idle' }).words).toBe('Idle')
  expect(scheduleWords(task)).toBe('Every Mon, Wed at 08:30')
  expect(tr('{0} 篇帖子和回复', 1)).toBe('1 post or reply')
  await setLanguage('zh-CN')
  expect(scheduleWords(task)).toBe('每周一、三 08:30')
})
