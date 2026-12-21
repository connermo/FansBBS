import { mount, unmount } from 'svelte'
import MusicPlayer from '../components/MusicPlayer.svelte'

export function mountMusic(card, preview = false) {
  const fallback = card.querySelector('span')
  const player = mount(MusicPlayer, {
    target: card,
    props: { href: card.dataset.music, title: fallback.textContent, preview },
  })
  return () => unmount(player)
}
