import { describe, expect, it } from 'vitest'
import { detect, explain, preset, problems, sorted, subjectLabel, summary } from './permissions.js'

const groups = [
  { id: 5, name: '核心组' },
  { id: 7, name: '测试组' },
]

describe('forum permissions', () => {
  it('names subjects and keeps them in order', () => {
    expect(['group:5', 'trust:2', 'users', 'everyone', 'group:99'].map((s) => subjectLabel(s, groups))).toEqual([
      '核心组',
      '信任 2 级以上',
      '登录用户',
      '所有人',
      '群组 #99',
    ])
    expect(sorted(['group:7', 'trust:3', 'group:5', 'users', 'trust:1', 'users'])).toEqual(['users', 'trust:1', 'trust:3', 'group:5', 'group:7'])
  })

  it('knows a preset when it sees one, in any order', () => {
    expect(detect(preset('public'))).toEqual({ key: 'public' })
    expect(detect(preset('announce'))).toEqual({ key: 'announce' })
    expect(detect(preset('readonly'))).toEqual({ key: 'readonly' })
    expect(detect(preset('threshold', { level: 3 }))).toEqual({ key: 'threshold', level: 3 })
    expect(detect(preset('private', { groups: ['group:7', 'group:5'] }))).toEqual({ key: 'private', groups: ['group:5', 'group:7'] })
    expect(detect({ ...preset('public'), upload: ['trust:1'] })).toEqual({ key: 'custom' })
    expect(detect({ view: [], reply: [], post: [], upload: [] })).toEqual({ key: 'custom' })
  })

  it('sums up a forum in a line', () => {
    expect(summary(preset('public'), groups)).toBe('')
    expect(summary(preset('threshold', { level: 2 }), groups)).toBe('信任 2 级以上可发帖')
    expect(summary(preset('private', { groups: ['group:5'] }), groups)).toBe('私有：核心组')
    expect(summary({ view: ['everyone'], reply: ['users'], post: ['group:5'], upload: [] }, groups)).toBe(
      '浏览：所有人；回复：登录用户；发新帖：核心组；上传图片和附件：仅版主',
    )
  })

  it('finds those given an action they cannot reach', () => {
    expect(problems(preset('public'))).toEqual([])
    expect(problems({ view: ['trust:2'], reply: ['trust:3', 'trust:1'], post: ['group:5'], upload: [] }, groups)).toEqual([
      '信任 1 级以上能回复，却不能浏览，实际上做不了。',
      '核心组能发新帖，却不能浏览，实际上做不了。',
    ])
    expect(problems({ view: ['users'], reply: ['group:5'], post: ['everyone'], upload: [] }, groups)).toEqual([
      '所有人能发新帖，却不能浏览，实际上做不了。',
    ])
  })

  it('says what one person may do, and why', () => {
    const perms = { view: ['everyone'], reply: ['users'], post: ['trust:2', 'group:5'], upload: [] }
    const carol = { role: 'user', trust_level: 1, group_ids: [5], moderator: false }
    expect(explain(perms, carol, groups).map((r) => [r.key, r.ok, r.why])).toEqual([
      ['view', true, '所有人都可以'],
      ['reply', true, '登录用户都可以'],
      ['post', true, '在「核心组」群组里'],
      ['upload', false, '只有版主能上传'],
    ])
    const dave = { ...carol, group_ids: [] }
    expect(explain(perms, dave, groups)[2]).toMatchObject({ ok: false, why: '需要：信任 2 级以上、核心组' })
    expect(explain(perms, { ...dave, trust_level: 3 }, groups)[2]).toMatchObject({ ok: true, why: '信任等级 3，达到 2 级' })
    expect(explain({ ...perms, view: ['group:7'] }, carol, groups)[1]).toMatchObject({ ok: false, why: '登录用户都可以，但不能浏览' })
    expect(explain(perms, { ...carol, parentHidden: true }, groups)[0]).toMatchObject({ ok: false, why: '看不到上级版块' })
    expect(explain(perms, { ...dave, moderator: true }, groups).every((r) => r.ok && r.why === '这个版块的版主，不受限制')).toBe(true)
  })
})
