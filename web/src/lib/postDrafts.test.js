import { beforeEach, expect, it } from 'vitest'
import { readPostDraft, writePostDraft, removePostDraft } from './postDrafts.js'
beforeEach(() => localStorage.clear())
it('keeps edits separate by account and post and removes only the saved draft', () => {
  const draft = { title: '修改后的标题', body: '修改后的正文', tags: ['草稿'] }
  writePostDraft(1, 10, draft)
  writePostDraft(1, 20, { ...draft, title: '另一篇' })
  expect(readPostDraft(2, 10)).toBeNull()
  expect(readPostDraft(1, 10)).toEqual(draft)
  removePostDraft(1, 10)
  expect(readPostDraft(1, 10)).toBeNull()
  expect(readPostDraft(1, 20).title).toBe('另一篇')
})
