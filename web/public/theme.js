// Run before styles and the app load, so a saved dark theme never flashes light.
// Kept external to respect the site's script-src 'self' policy.
(() => {
  let preference = 'system'
  try {
    const stored = localStorage.getItem('fansbbs.theme')
    if (stored === 'light' || stored === 'dark') preference = stored
    document.documentElement.dataset.palette = localStorage.getItem('fansbbs.palette') || 'default'
  } catch {
    // Browsing without storage still follows the system.
  }
  const dark = preference === 'dark' || (preference === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.themePreference = preference
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
})()

;
// Start anonymous site discovery while the application bundle is downloading.
// Signed-in visitors keep the authenticated client's normal startup path.
(() => {
  if (typeof window === 'undefined' || typeof fetch !== 'function') return
  try { if (JSON.parse(localStorage.getItem('fansbbs.session'))?.token) return } catch { return }
  window.__fansbbsSite = fetch('/api/v1/site', { cache: 'no-store', signal: AbortSignal.timeout(20000) })
    .then((response) => response.ok ? response.json() : null).catch(() => null)
})()
