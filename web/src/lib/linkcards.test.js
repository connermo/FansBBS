import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { duration, githubState, linkCard, loadLinkCards, forgetLinkPreviews } from './linkcards.js'
import { renderMarkdown } from './markdown.js'

const reply = (body) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })

describe('link cards', () => {
  let fetchMock
  beforeEach(() => {
    forgetLinkPreviews()
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.useRealTimers())

  const mount = (source) => {
    const root = document.createElement('div')
    root.innerHTML = renderMarkdown(source)
    document.body.replaceChildren(root)
    return root
  }

  it('are asked for in one request and filled in', async () => {
    fetchMock.mockResolvedValue(
      reply({
        items: [
          { url: 'https://example.com/a', status: 'ok', kind: 'page', site_name: '某博客', title: '<b>标题</b>', description: '说明', image_url: '/media/links/1?v=2' },
          { url: 'https://example.com/b', status: 'failed' },
          {
            url: 'https://www.bilibili.com/video/BV1GJ411x7h7',
            status: 'ok',
            kind: 'bilibili',
            title: '官方 MV',
            details: { author: '索尼音乐', duration: 213, views: 12345 },
            image_url: '/media/links/3?v=1',
          },
        ],
      }),
    )
    const root = mount('https://example.com/a\n\nhttps://example.com/b\n\nhttps://www.bilibili.com/video/BV1GJ411x7h7')
    loadLinkCards(root)
    await vi.waitFor(() => expect(root.querySelector('a[data-card]')).not.toBeNull())
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const asked = new URL(fetchMock.mock.calls[0][0], 'http://x').searchParams.getAll('url')
    expect(asked).toEqual(['https://example.com/a', 'https://example.com/b', 'https://www.bilibili.com/video/BV1GJ411x7h7'])

    const card = root.querySelector('a[data-card]')
    expect(card.getAttribute('href')).toBe('https://example.com/a')
    expect(card.querySelector('[data-card-title]').textContent).toBe('<b>标题</b>')
    expect(card.querySelector('b')).toBeNull()
    expect(card.querySelector('img').getAttribute('src')).toBe('/media/links/1?v=2')
    // One that failed stays a plain link.
    const places = root.querySelectorAll('[data-link-card]')
    expect(places[1].querySelector('[data-card]')).toBeNull()
    expect(places[1].querySelector('a').getAttribute('href')).toBe('https://example.com/b')

    await vi.waitFor(() => expect(root.querySelector('[data-video-dressed]')).not.toBeNull())
    const play = root.querySelector('[data-video-play]')
    expect(play.querySelector('[data-video-label]').textContent).toBe('官方 MV')
    expect(play.querySelector('[data-video-note]').textContent).toBe('索尼音乐 · 3:33 · 1.2万 次播放 · 点击播放，将连接 bilibili.com')
    expect(play.querySelector('img[data-video-cover]').getAttribute('src')).toBe('/media/links/3?v=1')

    // Shown again, they are not asked for again.
    loadLinkCards(mount('https://example.com/a'))
    await Promise.resolve()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('are asked for again while being fetched', async () => {
    vi.useFakeTimers()
    fetchMock
      .mockResolvedValueOnce(reply({ items: [{ url: 'https://example.com/slow', status: 'pending' }] }))
      .mockResolvedValueOnce(reply({ items: [{ url: 'https://example.com/slow', status: 'ok', kind: 'page', title: '终于' }] }))
    const root = mount('https://example.com/slow')
    loadLinkCards(root)
    await vi.advanceTimersByTimeAsync(3500)
    await vi.waitFor(() => expect(root.querySelector('[data-card-title]')?.textContent).toBe('终于'))
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('tell GitHub issues and pull requests by state', () => {
    const card = linkCard('https://github.com/a/b/pull/7', {
      kind: 'github_pull',
      title: '修调度器',
      details: { repo: 'a/b', number: 7, state: 'merged', author: 'alice', comments: 3, labels: ['bug'] },
      image_url: '/media/links/9?v=1',
    })
    expect(card.querySelector('[data-card-site]').textContent).toBe('GitHub · a/b #7')
    expect(card.querySelector('[data-card-state]').textContent).toBe('已合并')
    expect(card.querySelector('[data-card-meta]').textContent).toBe('已合并alice3 条评论bug')
    expect(card.querySelector('img').dataset.shape).toBe('avatar')
    expect(githubState('github_issue', { state: 'closed', state_reason: 'not_planned' })[0]).toBe('不处理')
    expect(githubState('github_issue', { state: 'closed', state_reason: 'completed' })[0]).toBe('已完成')
    expect(githubState('github_pull', { state: 'closed' })[0]).toBe('已关闭')
    const repo = linkCard('https://github.com/torvalds/linux', { kind: 'github_repo', site_name: 'GitHub', title: 'torvalds/linux', details: { stars: 190000, language: 'C' } })
    expect(repo.querySelector('[data-card-meta]').textContent).toBe('★ 19万C')
  })

  it('write durations as a player does', () => {
    expect(duration(213)).toBe('3:33')
    expect(duration(3725)).toBe('1:02:05')
    expect(duration(0)).toBe('0:00')
  })
})
