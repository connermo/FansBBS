import { describe, expect, it } from 'vitest'
import { parseVideo, playerURL, playVideo } from './embeds.js'
import { renderMarkdown } from './markdown.js'

const dom = (source) => {
  const root = document.createElement('div')
  root.innerHTML = renderMarkdown(source)
  return root
}

describe('parseVideo', () => {
  it('reads the links people paste', () => {
    expect(parseVideo('https://www.bilibili.com/video/BV1GJ411x7h7/?spm_id_from=333&p=2&t=90')).toEqual({ site: 'bilibili', id: 'BV1GJ411x7h7', page: 2, start: 90 })
    expect(parseVideo('https://m.bilibili.com/video/av170001')).toEqual({ site: 'bilibili', id: 'av170001', page: 1, start: 0 })
    expect(parseVideo('https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1m30s')).toEqual({ site: 'youtube', id: 'dQw4w9WgXcQ', start: 90 })
    expect(parseVideo('https://youtu.be/dQw4w9WgXcQ?si=x')).toEqual({ site: 'youtube', id: 'dQw4w9WgXcQ', start: 0 })
    expect(parseVideo('https://youtube.com/shorts/dQw4w9WgXcQ')?.id).toBe('dQw4w9WgXcQ')
  })

  it('leaves other links alone', () => {
    for (const href of [
      'https://www.bilibili.com/',
      'https://space.bilibili.com/123',
      'https://www.bilibili.com/video/BV1GJ411x7h7/extra',
      'https://www.youtube.com/watch?v=short',
      'https://www.youtube.com/@channel',
      'https://evil.example/youtube.com/watch?v=dQw4w9WgXcQ',
      'https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ',
      'javascript:alert(1)',
      'not a url',
    ]) {
      expect(parseVideo(href), href).toBeNull()
    }
  })

  it('plays from the sites’ embed addresses', () => {
    expect(playerURL({ site: 'bilibili', id: 'BV1GJ411x7h7', page: 2, start: 90 })).toBe(
      'https://player.bilibili.com/player.html?bvid=BV1GJ411x7h7&page=2&t=90&autoplay=1',
    )
    expect(playerURL({ site: 'bilibili', id: 'av170001', page: 1 })).toContain('aid=170001')
    expect(playerURL({ site: 'youtube', id: 'dQw4w9WgXcQ', start: 0 })).toBe('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?autoplay=1&rel=0')
  })
})

describe('video cards', () => {
  it('replace a bare link on a line of its own, and nothing is loaded until played', () => {
    const root = dom('先看这个：\nhttps://www.bilibili.com/video/BV1GJ411x7h7\n看完再说')
    const figure = root.querySelector('figure[data-video="bilibili"]')
    expect(figure).not.toBeNull()
    expect(root.querySelector('iframe')).toBeNull()
    const paragraphs = [...root.querySelectorAll('p')].map((p) => p.textContent.trim())
    expect(paragraphs).toEqual(['先看这个：', '看完再说'])
    expect(figure.dataset.videoHref).toBe('https://www.bilibili.com/video/BV1GJ411x7h7')
    expect(figure.querySelector('a, figcaption')).toBeNull()

    playVideo(figure)
    const frame = figure.querySelector('iframe')
    expect(frame.getAttribute('src')).toBe('https://player.bilibili.com/player.html?bvid=BV1GJ411x7h7&page=1&autoplay=1')
    expect(frame.getAttribute('sandbox')).not.toContain('allow-top-navigation')
    expect(figure.querySelector('[data-video-play]')).toBeNull()
  })

  it('make one card per link, in order', () => {
    const root = dom('https://youtu.be/dQw4w9WgXcQ\nhttps://www.bilibili.com/video/BV1GJ411x7h7')
    expect([...root.querySelectorAll('figure')].map((f) => f.dataset.video)).toEqual(['youtube', 'bilibili'])
    expect(root.querySelector('p')).toBeNull()
  })

  it('leave links inside a sentence, given their own words, or in code', () => {
    const root = dom(
      '看 https://youtu.be/dQw4w9WgXcQ 这个\n\n[这个视频](https://youtu.be/dQw4w9WgXcQ)\n\n`https://youtu.be/dQw4w9WgXcQ`\n\n- https://youtu.be/dQw4w9WgXcQ',
    )
    expect(root.querySelector('figure')).toBeNull()
    expect(root.querySelectorAll('a')).toHaveLength(3)
  })

  it('cannot be written by a post', () => {
    const root = dom('<figure data-video="youtube" data-video-id="dQw4w9WgXcQ"><p>假的</p></figure>')
    const figure = root.querySelector('figure')
    expect(figure?.hasAttribute('data-video') ?? false).toBe(false)
    expect(figure?.hasAttribute('data-video-id') ?? false).toBe(false)
  })

  it('play only what checks out', () => {
    const figure = document.createElement('figure')
    figure.dataset.video = 'youtube'
    figure.dataset.videoId = '"><script>'
    figure.innerHTML = '<button data-video-play></button>'
    playVideo(figure)
    expect(figure.querySelector('iframe')).toBeNull()
  })
})

describe('link places', () => {
  it('hold a bare link on its own line until its card is known', () => {
    const root = dom('看这个：\nhttps://github.com/torvalds/linux\n\n句中 https://example.com/a 不算')
    const place = root.querySelector('[data-link-card]')
    expect(place.dataset.href).toBe('https://github.com/torvalds/linux')
    expect(place.querySelector('a').getAttribute('href')).toBe('https://github.com/torvalds/linux')
    expect(root.querySelectorAll('[data-link-card]')).toHaveLength(1)
  })

  it('cannot be written by a post', () => {
    const root = dom('<div data-link-card data-href="https://evil.example" data-card-title="x">字</div>')
    const div = root.querySelector('div')
    expect([...div.attributes].map((a) => a.name)).toEqual([])
  })
})

describe('music embeds', () => {
  it('keeps music labels playable only on standalone audio links', () => {
    for (const href of ['https://example.org/song.mp3', '/media/' + 'a'.repeat(64) + '.wav']) {
      const link = `[🎵 夏日来信 · 林溪 · 远山](${href})`
      expect(dom(link).querySelector('[data-music]')?.dataset.music).toBe(href)
      expect(dom('听听 ' + link).querySelector('[data-music]')).toBeNull()
    }
  })

  it('renders a standalone audio link with a plain text fallback', () => {
    const href = 'https://cdn.example.com/My%20Song.MP3?v=1&key=2'
    const root = dom(`<p width="75%"><a href="${href}">${href}</a></p>`)
    const player = root.querySelector('figure[data-music][width="75%"]')
    expect(player?.dataset.music).toBe(href)
    expect(player.textContent).toBe('My Song.MP3')
    expect(root.querySelector('a')).toBeNull()
    expect(root.querySelector('[data-link-card]')).toBeNull()
    expect(dom('https://example.org/song.ogg').querySelector('[data-music]')).toBeTruthy()
  })

  it('keeps inline and named links intact and rejects unsafe or spoofed embeds', () => {
    for (const source of [
      'See https://example.org/song.mp3',
      '[track](https://example.org/song.mp3)',
      'http://example.org/song.mp3',
      'https://example.org/page?name=song.mp3',
      'https://user:password@example.org/song.mp3',
      '<figure data-music><audio autoplay src="https://example.org/song.mp3"></audio></figure>',
    ]) {
      expect(dom(source).querySelector('audio, [data-music]')).toBeNull()
    }
  })
})

describe('uploaded media', () => {
  const base = '/media/' + 'c'.repeat(64)
  const card = (href) => dom(`[${href}](${href})`)
  it('shows a local video with an uploaded poster and supports audio', () => {
    const video = card(base + '.webm#fansbbs-cover=' + base + '.jpg').querySelector('video')
    expect(video.getAttribute('src')).toBe(base + '.webm')
    expect(video.getAttribute('poster')).toBe(base + '.jpg')
    expect(video.controls).toBe(true)
    expect(video.autoplay).toBe(false)
    expect(card(base + '.mp3').querySelector('figure[data-music]')).toBeTruthy()
  })
  it('rejects forged paths, remote posters, raw HTML, and inline links', () => {
    for (const href of [base + '.mp4#fansbbs-cover=https://example.org/x.png', '/media/a.mp4', base + '.webm?x', 'https://example.org' + base + '.mp4']) {
      expect(card(href).querySelector('video')).toBeNull()
    }
    expect(dom(`<video src="${base}.mp4" autoplay></video>`).querySelector('video')).toBeNull()
    expect(dom(`[download](${base}.mp4)`).querySelector('video')).toBeNull()
  })
})
