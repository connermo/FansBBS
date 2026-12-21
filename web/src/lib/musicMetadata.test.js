import { expect, it, vi } from 'vitest'
import { api } from './api.js'
import { linkPreview } from './linkcards.js'
import { musicLabel } from './musicMetadata.js'

vi.mock('./api.js', () => ({ api: vi.fn() }))
vi.mock('./linkcards.js', () => ({ linkPreview: vi.fn() }))

it('writes local audio tags and falls back to the original filename on lookup failure', async () => {
  const hash = 'a'.repeat(64)
  const path = '/media/' + hash + '.mp3'
  api.mockResolvedValueOnce({ audio: { kind: 'audio', title: '曲名', details: { artist: '歌手', album: '专辑' } } })
  expect(await musicLabel(path, 'track.mp3')).toBe('🎵 曲名 · 歌手 · 专辑')
  expect(api).toHaveBeenCalledWith('GET', '/api/v1/media/' + hash)
  api.mockRejectedValueOnce(new Error('offline'))
  expect(await musicLabel(path, '曲名.mp3')).toBe('🎵 曲名')
})

it('keeps untrusted titles inside one link and omits missing fields', async () => {
  linkPreview.mockResolvedValueOnce({ kind: 'audio', title: 'A](url)\n[B', details: { artist: 'C' } })
  expect(await musicLabel('https://example.org/song.mp3', 'song.mp3')).toBe('🎵 A］(url) ［B · C')
})

it('includes credits and technical data without copying private or long free-form tags', async () => {
  linkPreview.mockResolvedValueOnce({
    kind: 'audio', title: '曲名',
    details: { composer: '甲', lyricist: '乙', date: '1999', genre: 'Jazz', isrc: 'TEST', sample_rate: 2822400, channels: 2, bits_per_sample: 1, lyrics: 'secret' },
  })
  expect(await musicLabel('https://example.org/song.dff', 'song.dff')).toBe(
    '🎵 曲名 · 作曲 甲 · 作词 乙 · 日期 1999 · 流派 Jazz · ISRC TEST · 2822400 Hz · 1 bit · 2 ch',
  )
})
