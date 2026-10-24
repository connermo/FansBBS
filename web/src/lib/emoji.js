// The emoji the picker offers, with their names and words to find them by
// in Chinese and their GitHub shortcodes, as scripts/emoji.mjs packs them.
// Posts keep the characters themselves, drawn by each reader's own system.
// Loaded the first time the picker or a :shortcode is asked for.

const recentKey = 'fansbbs.emoji.recent'
const recentMax = 27

let loading = null

// loadEmoji resolves to { groups: [{ key, name, items }], all }.
export function loadEmoji() {
  loading ??= import('./emoji-data.json').then((m) => unpack(m.default, drawable()))
  return loading
}

// unpack reads what scripts/emoji.mjs wrote, leaving out the emoji newer
// than version.
export function unpack(packed, version) {
  const all = []
  const groups = packed.map(([key, name, items]) => ({
    key,
    name,
    items: items
      .filter((e) => e[4] <= version)
      .map(([char, label, tags, codes]) => {
        const item = { char, name: label, tags: tags ? tags.split(' ') : [], codes: codes ? codes.split(' ') : [] }
        all.push(item)
        return item
      }),
  }))
  return { groups, all }
}

// One emoji each Emoji version brought, the newest first.
const probes = [
  [16, '🫩'],
  [15.1, '🐦‍🔥'],
  [15, '🫨'],
  [14, '🫠'],
  [13.1, '😶‍🌫️'],
  [13, '🥲'],
  [12.1, '🧑‍🦰'],
  [12, '🥱'],
  [11, '🥰'],
]

// drawable is the newest Emoji version this system's fonts draw: an emoji
// they lack comes out blank, as a box, or as its parts side by side.
function drawable() {
  try {
    const size = 20
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = size * 2
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    ctx.font = `${size}px "Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", sans-serif`
    ctx.textBaseline = 'top'
    const one = ctx.measureText('😀').width
    const colored = (char) => {
      ctx.clearRect(0, 0, canvas.width, canvas.height)
      ctx.fillText(char, 0, 0)
      const px = ctx.getImageData(0, 0, canvas.width, canvas.height).data
      for (let i = 0; i < px.length; i += 4) {
        if (px[i + 3] > 0 && (Math.abs(px[i] - px[i + 1]) > 20 || Math.abs(px[i + 1] - px[i + 2]) > 20)) return true
      }
      return false
    }
    for (const [version, char] of probes) {
      if (ctx.measureText(char).width <= one * 1.3 && colored(char)) return version
    }
    return 5
  } catch {
    return 13
  }
}

// search finds emoji by shortcode, name or tag, the closest first.
export function search(all, query, limit = 64) {
  const q = query.trim().toLowerCase().replace(/^:/, '').replace(/:$/, '')
  if (!q) return []
  const scored = []
  for (const item of all) {
    let score = 9
    if (item.codes.includes(q)) score = 0
    else if (item.name === q) score = 0
    else if (item.codes.some((c) => c.startsWith(q))) score = 1
    else if (item.tags.includes(q)) score = 2
    else if (item.name.includes(q)) score = 3
    else if (item.tags.some((t) => t.includes(q))) score = 4
    else if (q.length > 2 && item.codes.some((c) => c.includes(q))) score = 5
    if (score < 9) scored.push([score, item])
  }
  return scored
    .sort((a, b) => a[0] - b[0])
    .slice(0, limit)
    .map(([, item]) => item)
}

// The emoji someone picked last, the latest first; kept in this browser.
export function recentEmoji() {
  try {
    const list = JSON.parse(localStorage.getItem(recentKey) ?? '[]')
    return Array.isArray(list) ? list.filter((c) => typeof c === 'string') : []
  } catch {
    return []
  }
}

export function rememberEmoji(char) {
  const list = [char, ...recentEmoji().filter((c) => c !== char)].slice(0, recentMax)
  try {
    localStorage.setItem(recentKey, JSON.stringify(list))
  } catch {
    // Not kept; the picker still works.
  }
}

// insertAtCaret puts text where the cursor is in a text box, as typing would.
export function insertAtCaret(box, text) {
  const start = box.selectionStart ?? box.value.length
  const end = box.selectionEnd ?? start
  box.focus()
  box.setRangeText(text, start, end, 'end')
  box.dispatchEvent(new Event('input', { bubbles: true }))
}
