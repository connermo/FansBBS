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

import { agents, agentStatus, agentIndicator, askFor, moderationWords, plainText, toolLabel, waits } from './agents.svelte.js'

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
    expect(toolLabel('web_search', { query: 'linux 6.18', topic: 'news' })).toEqual({ words: '搜索新闻', detail: 'linux 6.18' })
    expect(toolLabel('fetch_url', { url: 'https://www.kernel.org/releases.html?x=1' })).toEqual({ words: '读取网页', detail: 'kernel.org/releases.html?x=1' })
  })
})

describe('agentStatus', () => {
  it('says how an agent stands, answering in this page or not', () => {
    expect(agentStatus({ id: 1, status: 'idle' })).toEqual({ status: 'idle', words: '空闲', tone: 'idle', line: '' })
    expect(agentStatus({ id: 1, status: 'unavailable' }).words).toBe('模型不可用')
    agents.answering[1] = true
    expect(agentStatus({ id: 1, status: 'idle' }).status).toBe('running')
    expect(agentStatus({ id: 1, status: 'disabled' }).status).toBe('disabled')
    delete agents.answering[1]
  })
})

describe('what waits to be confirmed', () => {
  it('names the action and its button', () => {
    expect(askFor('delete_post')).toEqual({ what: '删除帖子，连同它的回复', button: '删除', danger: true })
    expect(askFor('create_forum').button).toBe('新建')
    expect(askFor('create_forum_group')).toEqual({ what: '新建版块组', button: '新建', danger: false })
    expect(waits('create_forum_group')).toBe(true)
    expect(toolLabel('create_forum_group', { name: '技术' })).toEqual({ words: '新建版块组', detail: '技术' })
    expect(askFor('delete_task').danger).toBe(true)
    expect(waits('create_task') && !waits('list_tasks')).toBe(true)
    expect(toolLabel('create_task', '{"name":"周报"}')).toEqual({ words: '新建定时任务', detail: '周报' })
    expect(waits('send_message')).toBe(true)
    expect(waits('read_messages')).toBe(false)
    expect(askFor('delete_todo')).toEqual({what:'删除待办及其回复和处理记录',button:'删除',danger:true})
    expect(waits('create_todo') && waits('update_todo') && waits('act_on_todo')).toBe(true)
    expect(waits('list_todos') || waits('get_todo')).toBe(false)
  })
  it('puts a moderation in words', () => {
    expect(moderationWords({ id: 3, pinned: true, locked: false, forum_id: 2 }, (id) => `版块${id}`)).toEqual(['置顶', '移到「版块2」', '解除锁定'])
    expect(toolLabel('moderate_post', { id: 3 })).toEqual({ words: '处理帖子', detail: '#3' })
  })
})

describe('agent unread indicator', () => {
 it('uses green only for unread messages', () => {
  expect(agentIndicator({status:'idle',unread:false}).tone).toBe('idle')
  expect(agentIndicator({status:'idle',unread:true})).toEqual({tone:'unread',words:'有未读消息'})
  expect(agentIndicator({status:'running',unread:false}).tone).toBe('busy')
  expect(agentIndicator({status:'running',unread:true}).tone).toBe('unread')
 })
})
