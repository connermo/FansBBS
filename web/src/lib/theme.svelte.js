import { tr } from './i18n.svelte.js'
const key = 'fansbbs.theme'
const normalize = (value) => (value === 'light' || value === 'dark' ? value : 'system')

const paletteKey = 'fansbbs.palette'
export const palettes = [
  { value: 'default', get label() { return tr('经典绿') } },
  { value: 'lilac', get label() { return tr('灰调丁香') } },
  { value: 'mist', get label() { return tr('雾霾蓝') } },
  { value: 'adobe-flat', get label() { return tr('晴空蓝') } },
  { value: 'adobe-sandy', get label() { return tr('海岸砂岩') } },
  { value: 'adobe-neutral', get label() { return tr('雾蓝苔绿') } },
  { value: 'sage', get label() { return tr('鼠尾草绿') } },
  { value: 'adobe-honey', get label() { return tr('蜂蜜海湾') } },
  { value: 'clay', get label() { return tr('暖陶棕') } },
  { value: 'adobe-firenze', get label() { return tr('佛罗伦萨') } },
  { value: 'adobe-vintage', get label() { return tr('复古酒红') } },
  { value: 'rose', get label() { return tr('烟粉玫瑰') } },
]
const normalizePalette = (value) => palettes.some((p) => p.value === value) ? value : 'default'

export const theme = $state({ preference: 'system', palette: 'default' })

let transition
let fallbackTimer

const resolvedTheme = () =>
  theme.preference === 'dark' || (theme.preference === 'system' && matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light'

function applyTheme(animate = false) {
  const root = document.documentElement
  // Resolve when the snapshot is ready, so rapid clicks always apply the
  // latest choice, even if an earlier transition hasn't captured it yet.
  const update = () => {
    root.dataset.palette = theme.palette
    root.dataset.themePreference = theme.preference
    root.dataset.theme = resolvedTheme()
    root.style.colorScheme = root.dataset.theme
  }
  transition?.skipTransition()
  const unchanged = root.dataset.theme === resolvedTheme() && root.dataset.palette === theme.palette
  if (!animate || unchanged || matchMedia('(prefers-reduced-motion: reduce)').matches) {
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
  saveChoice(key, theme.preference)
}

export function setPalette(value) {
  theme.palette = normalizePalette(value)
  saveChoice(paletteKey, theme.palette)
}

function saveChoice(storageKey, value) {
  applyTheme(true)
  try {
    localStorage.setItem(storageKey, value)
  } catch {
    // The choice still lasts until this page is closed.
  }
}

export function initTheme() {
  // The blocking script in index.html has already restored the preference.
  theme.preference = normalize(document.documentElement.dataset.themePreference)
  theme.palette = normalizePalette(document.documentElement.dataset.palette)
  applyTheme()
  const media = matchMedia('(prefers-color-scheme: dark)')
  const changed = () => applyTheme(true)
  const stored = (event) => {
    if (event.storageArea !== localStorage || ![key, paletteKey, null].includes(event.key)) return
    if (event.key !== paletteKey) theme.preference = normalize(event.newValue)
    if (event.key !== key) theme.palette = normalizePalette(event.newValue)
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
