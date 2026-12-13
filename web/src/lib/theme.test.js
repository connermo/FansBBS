import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import { initTheme, setTheme, setPalette, theme } from './theme.svelte.js'

const bootstrap = readFileSync(resolve(dirname(fileURLToPath(import.meta.url)), '../../public/theme.js'), 'utf8')

describe('theme preference', () => {
  let media
  let cleanup

  beforeEach(() => {
    localStorage.clear()
    delete document.documentElement.dataset.themePreference
    delete document.documentElement.dataset.palette
    media = new EventTarget()
    media.matches = false
    vi.stubGlobal('matchMedia', (query) => query === '(prefers-color-scheme: dark)' ? media : { matches: false })
  })

  afterEach(() => {
    cleanup?.()
    delete document.startViewTransition
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('restores the palette before mount and keeps it independent of brightness', () => {
    localStorage.setItem('fansbbs.palette', 'adobe-neutral')
    runInNewContext(bootstrap, { document, localStorage, matchMedia })
    const { dataset } = document.documentElement
    expect(dataset.palette).toBe('adobe-neutral')
    cleanup = initTheme()
    expect(theme.palette).toBe('adobe-neutral')
    setTheme('dark')
    setPalette('adobe-honey')
    expect(dataset.theme).toBe('dark')
    expect(dataset.palette).toBe('adobe-honey')
    expect(localStorage.getItem('fansbbs.palette')).toBe('adobe-honey')
    window.dispatchEvent(new StorageEvent('storage', { key: 'fansbbs.palette', newValue: 'sage', storageArea: localStorage }))
    expect(theme.palette).toBe('sage')
    expect(theme.preference).toBe('dark')
    setPalette('unknown')
    expect(dataset.palette).toBe('default')
  })

  it('defaults to the system theme before the app loads without saving an explicit choice', () => {
    media.matches = true
    runInNewContext(bootstrap, { document, localStorage, matchMedia })
    cleanup = initTheme()
    expect(theme.preference).toBe('system')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('fansbbs.theme')).toBeNull()
  })

  it('keeps the latest choice when an older snapshot callback runs late', () => {
    let snapshot
    document.startViewTransition = vi.fn((update) => {
      snapshot = update
      return { ready: Promise.resolve(), finished: Promise.resolve(), skipTransition: vi.fn() }
    })
    cleanup = initTheme()
    expect(document.startViewTransition).not.toHaveBeenCalled()
    setTheme('dark')
    expect(document.startViewTransition).toHaveBeenCalledOnce()
    setTheme('light')
    snapshot()
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(localStorage.getItem('fansbbs.theme')).toBe('light')
  })

  it('switches immediately when reduced motion is preferred', () => {
    vi.stubGlobal('matchMedia', (query) => query === '(prefers-color-scheme: dark)' ? media : { matches: true })
    document.startViewTransition = vi.fn()
    cleanup = initTheme()
    setTheme('dark')
    expect(document.startViewTransition).not.toHaveBeenCalled()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.classList.contains('theme-changing')).toBe(false)
  })

  it('follows system changes until a theme is explicitly chosen', () => {
    cleanup = initTheme()
    expect(document.documentElement.dataset.theme).toBe('light')
    media.matches = true
    media.dispatchEvent(new Event('change'))
    expect(document.documentElement.dataset.theme).toBe('dark')

    setTheme('light')
    media.dispatchEvent(new Event('change'))
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(localStorage.getItem('fansbbs.theme')).toBe('light')

    setTheme('system')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')
  })

  it('keeps the preference restored before the app mounted', () => {
    document.documentElement.dataset.themePreference = 'dark'
    cleanup = initTheme()
    expect(theme.preference).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('updates other tabs and follows the system again when storage is cleared', () => {
    cleanup = initTheme()
    window.dispatchEvent(new StorageEvent('storage', { key: 'fansbbs.theme', newValue: 'dark', storageArea: localStorage }))
    expect(document.documentElement.dataset.theme).toBe('dark')

    window.dispatchEvent(new StorageEvent('storage', { key: 'fansbbs.theme', newValue: 'light', storageArea: sessionStorage }))
    expect(document.documentElement.dataset.theme).toBe('dark')

    window.dispatchEvent(new StorageEvent('storage', { key: null, storageArea: localStorage }))
    expect(theme.preference).toBe('system')
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('still switches when saving the preference is blocked', () => {
    cleanup = initTheme()
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('Storage blocked') })
    expect(() => setTheme('dark')).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('removes system and storage listeners when disposed', () => {
    cleanup = initTheme()
    cleanup()
    media.matches = true
    media.dispatchEvent(new Event('change'))
    window.dispatchEvent(new StorageEvent('storage', { key: 'fansbbs.theme', newValue: 'dark', storageArea: localStorage }))
    expect(document.documentElement.dataset.theme).toBe('light')
  })
})
