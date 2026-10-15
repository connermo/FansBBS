// What browsers keep to secure pages (HTTPS, or localhost), with a way
// round for the site opened over plain HTTP, as at a LAN address.

// A random UUID, as crypto.randomUUID makes; getRandomValues is there on
// any page.
export function randomId() {
  if (crypto.randomUUID) return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const hex = [...b].map((x) => x.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

// Puts text on the clipboard; without the clipboard API, by selecting it
// in a hidden box and copying that. Throws when neither works.
export async function copyText(text) {
  if (navigator.clipboard) return navigator.clipboard.writeText(text)
  const box = document.createElement('textarea')
  box.value = text
  box.setAttribute('readonly', '')
  box.style.position = 'fixed'
  box.style.opacity = '0'
  document.body.append(box)
  box.select()
  try {
    if (!document.execCommand('copy')) throw new Error('copy refused')
  } finally {
    box.remove()
  }
}
