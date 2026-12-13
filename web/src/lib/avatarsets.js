import { tr } from './i18n.svelte.js'
import { Avatar, Style } from '@dicebear/core'
import thumbs from '@dicebear/styles/thumbs.json'
import shapes from '@dicebear/styles/shapes.json'
import lorelei from '@dicebear/styles/lorelei-neutral.json'

const styles = { thumbs: new Style(thumbs), shapes: new Style(shapes), lorelei: new Style(lorelei) }

export function avatarChoices(style, seed) {
  return Array.from({ length: 24 }, (_, i) => new Avatar(styles[style], { seed: `${seed}-${i}`, size: 256 }).toDataUri())
}

export async function avatarFile(source) {
  const image = new Image()
  image.src = source
  await image.decode()
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 256
  const context = canvas.getContext('2d')
  if (!context) throw new Error(tr('浏览器暂时无法处理头像，请尝试上传图片'))
  context.drawImage(image, 0, 0, 256, 256)
  const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/png'))
  if (!blob) throw new Error(tr('头像转换失败，请重试'))
  return new File([blob], 'avatar.png', { type: 'image/png' })
}
