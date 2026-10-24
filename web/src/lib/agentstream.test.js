import { describe, expect, it } from 'vitest'
import { sseParser } from './agentstream.js'

describe('sseParser', () => {
  it('hands on whole events however the text is cut', () => {
    const got = []
    const feed = sseParser((type, value) => got.push([type, value]))
    const text = 'event: message\ndata: {"id":1,"body":"你好"}\n\n: ping\n\nevent: delta\ndata: {"id":2,"content":"a\\nb"}\n\nevent: done\ndata: {"done":true}\n\n'
    for (let i = 0; i < text.length; i += 3) feed(text.slice(i, i + 3))
    expect(got).toEqual([
      ['message', { id: 1, body: '你好' }],
      ['delta', { id: 2, content: 'a\nb' }],
      ['done', { done: true }],
    ])
  })

  it('reads CRLF and skips what is not JSON', () => {
    const got = []
    const feed = sseParser((type, value) => got.push([type, value]))
    feed('event: delta\r\ndata: nope\r\n\r\nevent: delta\r\ndata: {"x":1}\r\n\r\n')
    expect(got).toEqual([['delta', { x: 1 }]])
  })
})

import { plainText, toolLabel } from './agents.svelte.js'

describe('plainText', () => {
  it('takes the marks out of Markdown', () => {
    expect(plainText('**三句话讲 ftrace：**\n\n1. 它是 [ftrace](https://x) 的 `tracer`\n- 列表\n```sh\nls\n```\n> 引用')).toBe('三句话讲 ftrace： 它是 ftrace 的 tracer 列表 引用')
  })
})

describe('toolLabel', () => {
  it('names a call and what it asked', () => {
    expect(toolLabel('search_knowledge', '{"query":"systemd"}')).toEqual({ words: '搜索知识库', detail: 'systemd' })
    expect(toolLabel('get_post', { id: 4 })).toEqual({ words: '阅读帖子', detail: '#4' })
    expect(toolLabel('nope', 'not json')).toEqual({ words: 'nope', detail: '' })
  })
})
