import { tr } from './i18n.svelte.js'
import { uploadFile, uploadImage } from './api.js'
import { musicLabel } from './musicMetadata.js'
import { site } from './site.svelte.js'

export const formats = {
  audio: '.mp3,.m4a,.flac,.ogg,.wav,.opus,.aac,.dsf,.dff',
  video: '.mp4,.webm',
}

export function mediaKind(file) {
  const ext = file.name.slice(file.name.lastIndexOf('.')).toLowerCase()
  return Object.keys(formats).find((kind) => formats[kind].split(',').includes(ext))
}

export function mediaLimit(kind) {
  return site.limits?.[kind + '_upload_bytes'] ?? (20 << 20)
}

export function validateMedia(file, kind) {
  if (mediaKind(file) !== kind || !file.size) return tr('请选择有效的音视频文件')
  if (!mediaLimit(kind)) return tr('站点已停用这类文件上传')
  if (file.size > mediaLimit(kind)) return tr('附件不能超过 {0} MB', Math.floor(mediaLimit(kind) / (1 << 20)))
  return ''
}

// Decode one frame locally. If this browser cannot decode the codec, keep
// the video playable on other devices without a generated poster.
async function poster(file, signal) {
  const video = document.createElement('video')
  video.muted = true
  video.playsInline = true
  const url = URL.createObjectURL(file)
  const stop = AbortSignal.any([signal, AbortSignal.timeout(8000)])
  try {
    await new Promise((resolve, reject) => {
      stop.throwIfAborted()
      video.onloadeddata = resolve
      video.onerror = reject
      stop.addEventListener('abort', reject, { once: true })
      video.src = url
    })
    const canvas = document.createElement('canvas')
    const scale = Math.min(1, 960 / Math.max(video.videoWidth, video.videoHeight))
    canvas.width = Math.round(video.videoWidth * scale)
    canvas.height = Math.round(video.videoHeight * scale)
    canvas.getContext('2d').drawImage(video, 0, 0, canvas.width, canvas.height)
    return await new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.85))
  } catch {
    return null
  } finally {
    URL.revokeObjectURL(url)
    video.removeAttribute('src')
    video.load()
  }
}

export async function uploadMedia(file, { signal, progress }) {
  const kind = mediaKind(file)
  const error = validateMedia(file, kind)
  if (error) throw new Error(error)
  const frame = kind === 'video' ? poster(file, signal) : null
  const saved = await uploadFile(file, site.limits?.direct_upload_bytes, { signal, progress })
  const image = await frame
  signal.throwIfAborted()
  const cover = image && await uploadImage(image).catch(() => null)
  signal.throwIfAborted()
  const href = saved.path + (cover ? '#fansbbs-cover=' + cover.path : '')
  const label = kind === 'audio' ? await musicLabel(href, file.name) : href
  signal.throwIfAborted()
  return { href, label }
}
