const key = 'fansbbs.theme'
const normalize = (value) => (value === 'light' || value === 'dark' ? value : 'system')

export const theme = $state({ preference: 'system' })

let transition
let fallbackTimer

const resolvedTheme = () =>
  theme.preference === 'dark' || (theme.preference === 'system' && matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light'

function applyTheme(animate = false) {
  const root = document.documentElement
  // Resolve when the snapshot is ready, so rapid clicks always apply the
  // latest choice, even if an earlier transition hasn't captured it yet.
  const update = () => {
    root.dataset.themePreference = theme.preference
    root.dataset.theme = resolvedTheme()
    root.style.colorScheme = root.dataset.theme
  }
  transition?.skipTransition()
  if (!animate || root.dataset.theme === resolvedTheme() || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    update()
  } else if (document.startViewTransition) {
    const current = document.startViewTransition(update)
    transition = current
    // Skipping an unfinished snapshot rejects ready, but the new choice
    // still applies. Treat that expected cancellation as handled.
    current.ready.catch(() => {})
    current.finished.catch(() => {}).finally(() => {
      if (transition === current) transition = null
    })
  } else {
    // Older browsers interpolate colours, only while a theme is changing.
    root.classList.add('theme-changing')
    root.getBoundingClientRect()
    update()
    clearTimeout(fallbackTimer)
    fallbackTimer = setTimeout(() => root.classList.remove('theme-changing'), 320)
  }
}

export function setTheme(preference) {
  theme.preference = normalize(preference)
  applyTheme(true)
  try {
    localStorage.setItem(key, theme.preference)
  } catch {
    // The choice still lasts until this page is closed.
  }
}

export function initTheme() {
  // The blocking script in index.html has already restored the preference.
  theme.preference = normalize(document.documentElement.dataset.themePreference)
  applyTheme()
  const media = matchMedia('(prefers-color-scheme: dark)')
  const changed = () => applyTheme(true)
  const stored = (event) => {
    if (event.storageArea !== localStorage || (event.key !== key && event.key !== null)) return
    theme.preference = normalize(event.newValue)
    applyTheme(true)
  }
  media.addEventListener('change', changed)
  window.addEventListener('storage', stored)
  return () => {
    media.removeEventListener('change', changed)
    window.removeEventListener('storage', stored)
    transition?.skipTransition()
    clearTimeout(fallbackTimer)
    document.documentElement.classList.remove('theme-changing')
  }
}
