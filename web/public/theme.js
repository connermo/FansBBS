// Run before styles and the app load, so a saved dark theme never flashes light.
// Kept external to respect the site's script-src 'self' policy.
(() => {
  let preference = 'system'
  try {
    const stored = localStorage.getItem('fansbbs.theme')
    if (stored === 'light' || stored === 'dark') preference = stored
  } catch {
    // Browsing without storage still follows the system.
  }
  const dark = preference === 'dark' || (preference === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.themePreference = preference
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
})()
