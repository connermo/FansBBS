import { tr } from './i18n.svelte.js'
import { api } from './api.js'
import { localMedia, musicSource } from './embeds.js'
import { linkPreview } from './linkcards.js'

export async function musicMetadata(href) {
  const { src } = musicSource(href)
  const media = localMedia(src)
  const item = media
    ? await api('GET', '/api/v1/media/' + media.hash).then((info) => info.audio).catch(() => null)
    : await linkPreview(src)
  return item?.kind === 'audio' ? item : null
}

// Only include recognised fields. Free-form comments, lyrics and private
// frames should never be copied into a post automatically.
export function musicDetails(details = {}) {
  const parts = []
  if (details.album_artist) parts.push(tr('专辑艺人 {0}', details.album_artist))
  if (details.subtitle) parts.push(tr('副标题 {0}', details.subtitle))
  if (details.composer) parts.push(tr('作曲 {0}', details.composer))
  if (details.lyricist) parts.push(tr('作词 {0}', details.lyricist))
  if (details.arranger) parts.push(tr('编曲 {0}', details.arranger))
  if (details.conductor) parts.push(tr('指挥 {0}', details.conductor))
  if (details.performer) parts.push(tr('演奏 {0}', details.performer))
  if (details.remixer) parts.push(tr('混音 {0}', details.remixer))
  if (details.date) parts.push(tr('日期 {0}', details.date))
  if (details.genre) parts.push(tr('流派 {0}', details.genre))
  if (details.track) parts.push(tr('曲目 {0}', details.track))
  if (details.disc) parts.push(tr('碟号 {0}', details.disc))
  if (details.language) parts.push(tr('语言 {0}', details.language))
  if (details.label) parts.push(tr('厂牌 {0}', details.label))
  if (details.copyright) parts.push(tr('版权 {0}', details.copyright))
  if (details.catalog_number) parts.push(tr('目录号 {0}', details.catalog_number))
  if (details.isrc) parts.push(tr('ISRC {0}', details.isrc))
  if (details.bpm) parts.push(tr('BPM {0}', details.bpm))
  if (details.mood) parts.push(tr('情绪 {0}', details.mood))
  if (details.key) parts.push(tr('调性 {0}', details.key))
  if (details.sample_rate) parts.push(details.sample_rate + ' Hz')
  if (details.bits_per_sample) parts.push(details.bits_per_sample + ' bit')
  if (details.channels) parts.push(details.channels + ' ch')
  if (details.duration) parts.push(Math.round(details.duration * 1000) / 1000 + ' s')
  return parts
}

export async function musicLabel(href, filename) {
  // A slow preview must not block insertion indefinitely.
  let timer
  const timeout = new Promise((resolve) => { timer = setTimeout(() => resolve(null), 8000) })
  const item = await Promise.race([musicMetadata(href), timeout]).finally(() => clearTimeout(timer))
  const title = item?.title || filename.replace(/\.[^.]+$/, '') || filename
  const label = [title, item?.details?.artist, item?.details?.album, ...musicDetails(item?.details)].filter(Boolean).join(' · ')
  // Keep untrusted tags on one line and inside the Markdown link.
  return '🎵 ' + label.replace(/\s+/g, ' ').trim().replace(/[\[\]\\<>`*~]/g, (ch) => String.fromCharCode(ch.charCodeAt(0) + 0xfee0))
}
