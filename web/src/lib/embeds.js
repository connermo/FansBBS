import { tr } from './i18n.svelte.js'
// Links on a line of their own. One to a video from Bilibili or YouTube
// plays in the page. The post keeps only the link; the page shows a
// card in its place, and the player is loaded, from the site's own address
// for it, only when the reader asks for it: until then the page asks
// nothing of either site, which many readers cannot reach anyway.

// Only exact, site-relative upload paths may create a local media player.
export function localMedia(href) {
  const match = /^\/media\/([a-f0-9]{64})\.(mp3|flac|m4a|wav|ogg|opus|aac|dsf|dff|mp4|webm)(?:#fansbbs-cover=(\/media\/[a-f0-9]{64}\.(?:png|jpe?g|gif|webp)))?$/.exec(href)
  if (!match) return null
  return { hash: match[1], ext: match[2], video: ['mp4', 'webm'].includes(match[2]), poster: match[3] }
}

export function localVideoCard(href) {
  const media = localMedia(href)
  if (!media?.video) return null
  const figure = document.createElement('figure')
  figure.dataset.video = 'local'
  const video = document.createElement('video')
  video.src = href.split('#')[0]
  if (media.poster) video.poster = media.poster
  video.controls = true
  video.playsInline = true
  video.preload = media.poster ? 'none' : 'metadata'
  video.setAttribute('aria-label', tr('视频'))
  figure.append(video)
  return figure
}

export function musicTitle(href) {
  const media = localMedia(href)
  if (media && !media.video) return tr('本地音乐') + '.' + media.ext
  if (!/^https:\/\/[^/\s]/i.test(href) || /[\s\\]/.test(href)) return null
  try {
    const url = new URL(href)
    if (url.username || url.password || !/\.(mp3|m4a|ogg|wav|flac|aac|opus|dsf|dff)$/i.test(url.pathname)) return null
    return decodeURIComponent(url.pathname.split('/').pop())
  } catch {
    return null
  }
}

// Keep the upload path visible to the forum's media reference scanner.
// A fragment never changes the signed request sent to the audio host.
export function musicSource(href) {
  const match = /[#&]fansbbs-cover=(\/media\/[a-f0-9]{64}\.(?:png|jpe?g|webp|gif))$/.exec(href)
  if (!match || !href.includes('#')) return { src: href, cover: '' }
  return { src: href.slice(0, match.index), cover: match[1] }
}

export function withMusicCover(href, cover) {
  const { src } = musicSource(href)
  return cover ? src + (src.includes('#') ? '&' : '#') + 'fansbbs-cover=' + cover : src
}

export function musicCard(href, title) {
  const figure = document.createElement('figure')
  figure.dataset.music = ''
  const link = document.createElement('a')
  link.href = href
  link.textContent = title
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  figure.append(link)
  return figure
}

export const videoSites = {
  bilibili: { get name() { return tr('B 站') }, get label() { return tr('B 站视频') }, host: 'bilibili.com' },
  youtube: { name: 'YouTube', get label() { return tr('YouTube 视频') }, host: 'youtube.com' },
}

const bilibiliID = /^(BV[0-9A-Za-z]{10}|av[0-9]{1,12})$/
const youtubeID = /^[0-9A-Za-z_-]{11}$/

// seconds reads a start time: 90, 90s or 1h2m3s.
function seconds(value) {
  if (!value) return 0
  if (/^\d+$/.test(value)) return Number(value)
  const m = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(value)
  if (!m || !m[0]) return 0
  return Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0)
}

// parseVideo reads a link to a video page, or returns null.
export function parseVideo(href) {
  let url
  try {
    url = new URL(href)
  } catch {
    return null
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') return null
  const host = url.hostname.toLowerCase().replace(/^(www|m)\./, '')
  const parts = url.pathname.split('/').filter(Boolean)
  const start = Math.min(seconds(url.searchParams.get('t') ?? url.searchParams.get('start') ?? ''), 360000)

  if (host === 'bilibili.com' && parts[0] === 'video' && parts.length === 2 && bilibiliID.test(parts[1])) {
    const p = Number(url.searchParams.get('p') ?? 1)
    return { site: 'bilibili', id: parts[1], page: Number.isInteger(p) && p >= 1 && p <= 9999 ? p : 1, start }
  }
  let id = null
  if (host === 'youtu.be' && parts.length === 1) id = parts[0]
  if (host === 'youtube.com' || host === 'music.youtube.com') {
    if (parts.length === 1 && parts[0] === 'watch') id = url.searchParams.get('v')
    if (parts.length === 2 && ['shorts', 'live', 'embed'].includes(parts[0])) id = parts[1]
  }
  if (id && youtubeID.test(id)) return { site: 'youtube', id, start }
  return null
}

// playerURL is where the player for a video is.
export function playerURL(video) {
  if (video.site === 'bilibili') {
    const q = new URLSearchParams()
    if (video.id.startsWith('BV')) q.set('bvid', video.id)
    else q.set('aid', video.id.slice(2))
    q.set('page', String(video.page ?? 1))
    if (video.start) q.set('t', String(video.start))
    q.set('autoplay', '1')
    return `https://player.bilibili.com/player.html?${q}`
  }
  const q = new URLSearchParams({ autoplay: '1', rel: '0' })
  if (video.start) q.set('start', String(video.start))
  return `https://www.youtube-nocookie.com/embed/${video.id}?${q}`
}

// Music links can carry a readable label in place of the bare address.
export function isBare(text, href) {
  if (text.startsWith('🎵 ') && musicTitle(href)) return true
  const strip = (s) => s.trim().replace(/^https?:\/\//i, '').replace(/\/$/, '')
  return strip(text) === strip(href ?? '')
}

const bare = (a) => isBare(a.textContent, a.getAttribute('href'))

const blank = (node) => node.nodeType === Node.TEXT_NODE && !node.nodeValue.trim()

// alone tells whether a is a line to itself in its paragraph.
function alone(a) {
  let prev = a.previousSibling
  while (prev && blank(prev)) prev = prev.previousSibling
  let next = a.nextSibling
  while (next && blank(next)) next = next.nextSibling
  return (!prev || prev.nodeName === 'BR') && (!next || next.nodeName === 'BR')
}

const playIcon =
  '<svg viewBox="0 0 24 24" width="28" height="28" aria-hidden="true"><path fill="currentColor" d="M8 5.5v13a1 1 0 0 0 1.5.86l11-6.5a1 1 0 0 0 0-1.72l-11-6.5A1 1 0 0 0 8 5.5z"/></svg>'

export function videoCard(video) {
  const site = videoSites[video.site]
  const figure = document.createElement('figure')
  figure.dataset.video = video.site
  figure.dataset.videoId = video.id
  if (video.page && video.page !== 1) figure.dataset.videoPage = String(video.page)
  if (video.start) figure.dataset.videoStart = String(video.start)

  const play = document.createElement('button')
  play.type = 'button'
  play.dataset.videoPlay = ''
  play.setAttribute('aria-label', tr('播放 {0}', site.label))
  play.innerHTML = playIcon
  const label = document.createElement('span')
  label.dataset.videoLabel = ''
  label.textContent = site.label
  const note = document.createElement('span')
  note.dataset.videoNote = ''
  note.textContent = tr('点击播放，将连接 {0}', site.host)
  play.append(label, note)

  figure.append(play)
  return figure
}

// embedLinks gives each bare link on a line of its own a block to itself,
// splitting its paragraph around it: a card that plays a video, or a place
// for a card that shows where the link leads, filled in once that is known.
export function embedLinks(root) {
  for (const a of [...root.querySelectorAll('p > a[href]')]) {
    const p = a.parentElement
    if (p?.nodeName !== 'P' || !bare(a) || !alone(a)) continue
    const href = a.getAttribute('href')
    if (!/^https?:\/\//i.test(href) && !localMedia(href)) continue
    const video = parseVideo(href)

    const before = document.createElement('p')
    const after = document.createElement('p')
    let into = before
    for (const node of [...p.childNodes]) {
      if (node === a) {
        into = after
        continue
      }
      into.append(node)
    }
    // The line breaks around the link went with it.
    while (before.lastChild && (blank(before.lastChild) || before.lastChild.nodeName === 'BR')) before.lastChild.remove()
    while (after.firstChild && (blank(after.firstChild) || after.firstChild.nodeName === 'BR')) after.firstChild.remove()

    const parts = []
    if (before.childNodes.length) parts.push(before)
    const title = musicTitle(href)
    if (localMedia(href)?.video) {
      parts.push(localVideoCard(href))
    } else if (title) {
      parts.push(musicCard(href, title))
    } else if (video) {
      const figure = videoCard(video)
      // Where the card's title and cover are asked for; the link itself is not shown.
      figure.dataset.videoHref = href
      parts.push(figure)
    } else {
      const place = document.createElement('div')
      place.dataset.linkCard = ''
      place.dataset.href = href
      place.append(a)
      parts.push(place)
    }
    if (after.childNodes.length) parts.push(after)
    const width = p.getAttribute('width')
    if (['25%', '50%', '75%', '100%'].includes(width)) {
      for (const part of parts) if (part.matches?.('figure[data-video], figure[data-music], [data-link-card]')) part.setAttribute('width', width)
    }
    p.replaceWith(...parts)
  }
}

// playVideo puts the player in the card's place. What it plays is read
// back from the card and checked again, never taken as an address.
export function playVideo(figure) {
  const site = figure.dataset.video
  const id = figure.dataset.videoId ?? ''
  if (!(site === 'bilibili' ? bilibiliID : site === 'youtube' ? youtubeID : null)?.test(id)) return
  const video = { site, id, page: Number(figure.dataset.videoPage ?? 1) || 1, start: Number(figure.dataset.videoStart ?? 0) || 0 }
  const frame = document.createElement('iframe')
  frame.src = playerURL(video)
  frame.title = videoSites[site].label
  frame.allow = 'autoplay; encrypted-media; picture-in-picture; fullscreen'
  frame.allowFullscreen = true
  // YouTube's player will not play without knowing which site it is on.
  frame.referrerPolicy = 'strict-origin-when-cross-origin'
  // The player may not take the reader away from the page.
  frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox allow-presentation')
  figure.querySelector('[data-video-play]')?.replaceWith(frame)
  figure.dataset.videoPlaying = ''
}
