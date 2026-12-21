import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import MusicPlayer from './MusicPlayer.svelte'
import { musicSource, withMusicCover } from '../lib/embeds.js'
import { linkPreview } from '../lib/linkcards.js'

vi.mock('../lib/linkcards.js', async (original) => ({ ...await original(), linkPreview: vi.fn() }))
afterEach(() => {
  cleanup()
  linkPreview.mockReset()
})

const src = 'https://example.org/song.mp3?key=abc#t=2'
const cover = '/media/' + 'a'.repeat(64) + '.jpg'
const tags = {
  kind: 'audio', title: '夏日来信', details: { artist: '林溪', album: '远山' }, image_url: '/media/links/1/image.jpg?v=2',
}

it('reads metadata without sending the custom cover path and keeps playback on the original URL', async () => {
  linkPreview.mockResolvedValue(tags)
  const href = withMusicCover(src, cover)
  const { container } = render(MusicPlayer, { href, title: 'song.mp3' })
  await screen.findByText('林溪 · 远山')
  expect(screen.getByText('夏日来信').closest('a')).toBeNull()
  expect(linkPreview).toHaveBeenCalledWith(src)
  expect(container.querySelector('audio').getAttribute('src')).toBe(src)
  const img = container.querySelector('img')
  expect(img.getAttribute('src')).toBe(cover)
  expect(container.querySelector('.sleeve svg')).toBeNull()
  await fireEvent.error(img)
  expect(img.getAttribute('src')).toBe(tags.image_url)
  await fireEvent.error(img)
  expect(container.querySelector('img')).toBeNull()
  expect(container.querySelector('.sleeve svg')).toBeTruthy()
})

it('uses embedded art by default, without accepting arbitrary cover URLs', async () => {
  linkPreview.mockResolvedValue(tags)
  const href = src + '&fansbbs-cover=https://outside.example/art.jpg'
  expect(musicSource(href).cover).toBe('')
  const { container } = render(MusicPlayer, { href, title: 'song.mp3' })
  await screen.findByText('夏日来信')
  expect(container.querySelector('img').getAttribute('src')).toBe(tags.image_url)
})

it('keeps the filename and original artwork when previews are disabled', async () => {
  linkPreview.mockResolvedValue(null)
  const { container } = render(MusicPlayer, { href: src, title: 'song.mp3' })
  await vi.waitFor(() => expect(linkPreview).toHaveBeenCalled())
  expect(screen.getByText('song').closest('a')).toBeNull()
  expect(screen.getByText('example.org')).toBeTruthy()
  expect(container.querySelector('img')).toBeNull()
})

it('keeps a relative upload path when mounting a card and reads its stored tags', async () => {
  const { mountMusic } = await import('../lib/music.js')
  const { musicCard } = await import('../lib/embeds.js')
  const hash = 'b'.repeat(64)
  const path = '/media/' + hash + '.mp3'
  const card = musicCard(path, 'track.mp3')
  document.body.append(card)
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ audio: tags })))
  vi.stubGlobal('fetch', fetch)
  const dispose = mountMusic(card)
  try {
    await screen.findByText('夏日来信')
    expect(fetch.mock.calls[0][0]).toBe('/api/v1/media/' + hash)
    expect(card.querySelector('a')).toBeNull()
    expect(card.querySelector('audio').getAttribute('src')).toBe(path)
    expect(linkPreview).not.toHaveBeenCalled()
  } finally {
    await dispose()
    card.remove()
    vi.unstubAllGlobals()
  }
})

it('starts below full volume and restores the selected level after muting', async () => {
  linkPreview.mockResolvedValue(null)
  const { container } = render(MusicPlayer, { href: src, title: 'song.mp3' })
  const audio = container.querySelector('audio')
  const slider = screen.getByRole('slider', { name: '音量' })
  expect(audio.volume).toBe(0.7)
  await fireEvent.input(slider, { target: { value: '35' } })
  expect(audio.volume).toBe(0.35)
  const mute = container.querySelector('.sound')
  await fireEvent.click(mute)
  expect(audio.muted).toBe(true)
  await fireEvent.click(mute)
  expect(audio.muted).toBe(false)
  expect(audio.volume).toBe(0.35)
})
