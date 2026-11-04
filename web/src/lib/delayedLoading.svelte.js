// Keep quick loads silent. Each request gets its own delay, cancelled when
// data arrives, the request changes, or the consuming component unmounts.
export function delayedLoading(pending, requestKey = () => null, delay = 100) {
  let shown = $state(false)
  $effect.pre(() => {
    const active = pending()
    requestKey()
    shown = false
    if (!active) return
    const timer = setTimeout(() => { shown = true }, delay)
    return () => clearTimeout(timer)
  })
  return { get visible() { return pending() && shown } }
}
