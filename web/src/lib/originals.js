// Originals of images fetched in the viewer, kept so that one fetched is
// shown at once the next time: in memory for the visit, and where the
// browser allows it (a secure page) in its storage, for the last few.

const kept = new Map()
const room = 50
const storage = typeof caches !== 'undefined' ? caches.open('fansbbs-originals').catch(() => null) : Promise.resolve(null)

// The original at path, if it is in memory.
export const keptOriginal = (path) => kept.get(path)

// The original at path from memory or the browser's storage, or null.
export async function findOriginal(path) {
  if (kept.has(path)) return kept.get(path)
  const cache = await storage
  const found = await cache?.match(path).catch(() => null)
  if (!found) return null
  const url = URL.createObjectURL(await found.blob())
  kept.set(path, url)
  return url
}

// Keeps an original fetched, and returns an address to show it by.
export async function keepOriginal(path, blob) {
  const url = URL.createObjectURL(blob)
  kept.set(path, url)
  const cache = await storage
  if (cache) {
    try {
      await cache.put(path, new Response(blob, { headers: { 'Content-Type': blob.type } }))
      // The oldest go once there are too many.
      const keys = await cache.keys()
      for (const old of keys.slice(0, Math.max(0, keys.length - room))) await cache.delete(old)
    } catch {
      // Full or refused: it stays for the visit.
    }
  }
  return url
}
