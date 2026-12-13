// Chinese source strings double as message IDs. A |suffix disambiguates
// different senses of a word and never appears in the rendered text.
// Register a catalog only after the translations are reviewed.
export const languages = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en', label: 'English' },
]
const storageKey = 'fansbbs.language'
const loaders = import.meta.glob('./locales/*.json', { import: 'default' })
export const language = $state({ preference: 'auto', locale: 'zh-CN' })
let messages = $state.raw({})
let request = 0

export function resolveLanguage(preference, preferred = navigator.languages) {
  if (normalize(preference) !== 'auto') return preference
  for (const tag of preferred) {
    const requested = tag.toLowerCase()
    const match = languages.find(({ value }) => value.toLowerCase() === requested)
      ?? languages.find(({ value }) => value.split('-')[0] === requested.split('-')[0])
    if (match) return match.value
  }
  return 'zh-CN'
}

async function apply(preference) {
  const id = ++request
  let locale = resolveLanguage(preference)
  let catalog = {}
  if (locale !== 'zh-CN') {
    try {
      catalog = await loaders[`./locales/${locale}.json`]()
    } catch {
      // Even a stale chunk URL after a deployment must not block startup.
      locale = 'zh-CN'
    }
  }
  if (id !== request) return
  language.preference = preference
  language.locale = locale
  messages = catalog
  document.documentElement.lang = locale
}

function normalize(value) {
  return languages.some(option => option.value === value) ? value : 'auto'
}

export function setLanguage(value) {
  const preference = normalize(value)
  try { localStorage.setItem(storageKey, preference) } catch { /* Session only. */ }
  return apply(preference)
}

export function initLanguage() {
  let saved
  try { saved = localStorage.getItem(storageKey) } catch { /* Browser default. */ }
  window.addEventListener('languagechange', () => {
    if (language.preference === 'auto') apply('auto')
  })
  window.addEventListener('storage', (event) => {
    if (event.key === storageKey) apply(normalize(event.newValue))
  })
  return apply(normalize(saved))
}

export function tr(key, ...args) {
  const value = messages[key] ?? key.split('|')[0]
  const pattern = typeof value === 'string' ? value : value[new Intl.PluralRules(language.locale).select(args[0])] ?? value.other
  return pattern.replace(/\{(\d+)\}/g, (_, index) => String(args[index]))
}
