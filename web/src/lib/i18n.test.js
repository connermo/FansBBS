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
