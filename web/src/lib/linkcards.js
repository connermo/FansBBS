import { language, tr } from './i18n.svelte.js'
// Cards for links on a line of their own: where the link leads, as the
// server fetched it. The page asks only the site; until there is an answer,
// or if there is none, the link stays a plain link.
import { api } from './api.js'
import { videoSites } from './embeds.js'

const batchSize = 20
const pendingRetries = 2
const retryAfter = 3000

// What is known of each link this visit, or the answer on its way.
const known = new Map()
let queue = new Map()
let flushing = null

function preview(url, tries = 0) {
  if (tries === 0 && known.has(url)) return known.get(url)
  const answer = new Promise((resolve) => {
    queue.set(url, { resolve, tries })
    flushing ??= Promise.resolve().then(flush)
  })
  known.set(url, answer)
  return answer
}

async function flush() {
  flushing = null
  const batch = [...queue]
  queue = new Map()
  for (let i = 0; i < batch.length; i += batchSize) {
    const part = batch.slice(i, i + batchSize)
    let items = null
    try {
      const query = part.map(([url]) => 'url=' + encodeURIComponent(url)).join('&')
      items = (await api('GET', '/api/v1/link-previews?' + query)).items
    } catch {
      // Asked again the next time a page shows the link.
      for (const [url, { resolve }] of part) {
        known.delete(url)
        resolve(null)
      }
      continue
    }
    const byURL = new Map(items.map((item) => [item.url, item]))
    for (const [url, { resolve, tries }] of part) {
      const item = byURL.get(url)
      if (item?.status === 'pending' && tries < pendingRetries) {
        setTimeout(() => resolve(preview(url, tries + 1)), retryAfter)
      } else {
        resolve(item?.status === 'ok' ? item : null)
      }
    }
  }
}

// linkPreview is what the server found at a link, or null while it has
// nothing to show.
export function linkPreview(url) {
  return preview(url)
}

// forgetLinkPreviews drops what is known, as when someone signs in: they may have
// links fetched that a visitor may not.
export function forgetLinkPreviews() {
  known.clear()
}

// loadLinkCards fills in the cards under root, and the titles and covers
// of its video cards.
export function loadLinkCards(root) {
  if (!root) return
  for (const place of root.querySelectorAll('[data-link-card]:not([data-link-asked])')) {
    place.dataset.linkAsked = ''
    preview(place.dataset.href).then((item) => {
      if (item && place.isConnected) place.replaceChildren(linkCard(place.dataset.href, item))
    })
  }
  for (const figure of root.querySelectorAll('figure[data-video]:not([data-link-asked])')) {
    figure.dataset.linkAsked = ''
    const href = figure.dataset.videoHref
    if (!href) continue
    preview(href).then((item) => {
      if (item && figure.isConnected && !('videoPlaying' in figure.dataset)) dressVideo(figure, item)
    })
  }
}

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag)
  for (const [name, value] of Object.entries(attrs)) {
    if (value !== undefined && value !== null && value !== false) node.setAttribute(name, value === true ? '' : value)
  }
  for (const child of children) {
    if (child !== null && child !== undefined && child !== '') node.append(child)
  }
  return node
}

const compact = () => new Intl.NumberFormat(language.locale, { notation: 'compact', maximumFractionDigits: 1 })

export function duration(seconds) {
  const s = Math.max(0, Math.round(seconds || 0))
  const hh = Math.floor(s / 3600)
  const mm = String(Math.floor((s % 3600) / 60)).padStart(hh ? 2 : 1, '0')
  const ss = String(s % 60).padStart(2, '0')
  return hh ? `${hh}:${mm}:${ss}` : `${mm}:${ss}`
}

// state is how an issue or pull request stands, in words and a tone.
export function githubState(kind, d) {
  switch (d.state) {
    case 'merged':
      return [tr('已合并'), 'merged']
    case 'draft':
      return [tr('草稿'), 'draft']
    case 'open':
      return [tr('开启'), 'open']
    case 'closed':
      if (kind === 'github_issue' && d.state_reason === 'not_planned') return [tr('不处理'), 'draft']
      return [kind === 'github_issue' ? tr('已完成') : tr('已关闭'), kind === 'github_issue' ? 'merged' : 'closed']
  }
  return [d.state ?? '', 'draft']
}

// linkCard is the card for a link, made of what the server found.
export function linkCard(href, item) {
  const d = item.details ?? {}
  let site = item.site_name
  const meta = []
  let shape = 'cover'
  switch (item.kind) {
    case 'github_repo':
      shape = 'avatar'
      meta.push(el('span', {}, `★ ${compact().format(d.stars ?? 0)}`))
      if (d.language) meta.push(el('span', {}, d.language))
      if (d.license) meta.push(el('span', {}, d.license))
      if (d.archived) meta.push(el('span', { 'data-card-state': 'draft' }, tr('已归档')))
      break
    case 'github_issue':
    case 'github_pull': {
      shape = 'avatar'
      site = `GitHub · ${d.repo} #${d.number}`
      const [words, tone] = githubState(item.kind, d)
      meta.push(el('span', { 'data-card-state': tone }, words))
      if (d.author) meta.push(el('span', {}, d.author))
      if (d.comments) meta.push(el('span', {}, tr('{0} 条评论', d.comments)))
      for (const label of d.labels ?? []) meta.push(el('span', { 'data-card-label': true }, label))
      break
    }
  }
  const text = el(
    'span',
    { 'data-card-text': true },
    el('span', { 'data-card-site': true }, site || new URL(href).hostname),
    el('span', { 'data-card-title': true }, item.title),
    item.description ? el('span', { 'data-card-desc': true }, item.description) : null,
    meta.length ? el('span', { 'data-card-meta': true }, ...meta) : null,
  )
  const image = item.image_url ? el('img', { 'data-card-image': true, 'data-shape': shape, src: item.image_url, alt: '', loading: 'lazy' }) : null
  return el('a', { 'data-card': item.kind, href, target: '_blank', rel: 'noopener noreferrer nofollow ugc' }, text, image)
}

// videoFacts are who made a video, how long it is and how often it was played.
export function videoFacts(item) {
  const d = item.details ?? {}
  return [d.author, d.duration ? duration(d.duration) : '', d.views ? tr('{0} 次播放', compact().format(d.views)) : ''].filter(Boolean)
}

// dressVideo gives a video card its title and cover.
export function dressVideo(figure, item) {
  const play = figure.querySelector('[data-video-play]')
  const site = videoSites[figure.dataset.video]
  if (!play || !site || (item.kind !== 'bilibili' && item.kind !== 'youtube')) return
  if (item.image_url) play.prepend(el('img', { 'data-video-cover': true, src: item.image_url, alt: '' }))
  play.querySelector('[data-video-label]').textContent = item.title
  play.querySelector('[data-video-note]').textContent = [...videoFacts(item), tr('点击播放，将连接 {0}', site.host)].join(' · ')
  play.setAttribute('aria-label', tr('播放 {0}：{1}', site.label, item.title))
  figure.dataset.videoDressed = ''
}
