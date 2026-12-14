import { mount, unmount } from 'svelte'
import MusicPlayer from '../components/MusicPlayer.svelte'

// Both Markdown HTML and editor decorations keep the same link as a fallback.
export function mountMusic(card, preview = false) {
  const link = card.querySelector('a')
  const player = mount(MusicPlayer, {
    target: card,
    props: { href: link.getAttribute('href'), title: link.textContent, preview },
  })
  return () => unmount(player)
}
