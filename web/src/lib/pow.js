// Solving the challenge registration asks for: the least number n such
// that SHA-256 of challenge + ':' + n starts with so many zero bits. Done
// here rather than with crypto.subtle, whose digest is a promise per try
// and far too slow for a quarter of a million of them.

const K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
  0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
  0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
  0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
])
const H0 = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19]
const w = new Uint32Array(64)

// Runs the 64-byte block of view at at through the hash state h.
function compress(h, view, at) {
  for (let i = 0; i < 16; i++) w[i] = view.getUint32(at + i * 4)
  for (let i = 16; i < 64; i++) {
    const a = w[i - 15]
    const b = w[i - 2]
    const s0 = ((a >>> 7) | (a << 25)) ^ ((a >>> 18) | (a << 14)) ^ (a >>> 3)
    const s1 = ((b >>> 17) | (b << 15)) ^ ((b >>> 19) | (b << 13)) ^ (b >>> 10)
    w[i] = (w[i - 16] + s0 + w[i - 7] + s1) | 0
  }
  let a = h[0]
  let b = h[1]
  let c = h[2]
  let d = h[3]
  let e = h[4]
  let f = h[5]
  let g = h[6]
  let hh = h[7]
  for (let i = 0; i < 64; i++) {
    const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7))
    const t1 = (hh + S1 + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0
    const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10))
    const t2 = (S0 + ((a & b) ^ (a & c) ^ (b & c))) | 0
    hh = g
    g = f
    f = e
    e = (d + t1) | 0
    d = c
    c = b
    b = a
    a = (t1 + t2) | 0
  }
  h[0] += a
  h[1] += b
  h[2] += c
  h[3] += d
  h[4] += e
  h[5] += f
  h[6] += g
  h[7] += hh
}

// Pads the end of a message, the bytes after its whole blocks, into data,
// for a message of length bytes in all; returns the bytes to compress.
function pad(data, tail, length) {
  const size = tail + 9 <= 64 ? 64 : 128
  data.fill(0, tail, size)
  data[tail] = 0x80
  // The length in bits, big-endian, in the last eight bytes.
  const bitsLow = (length * 8) >>> 0
  const bitsHigh = Math.floor(length / 0x20000000)
  for (let i = 0; i < 4; i++) {
    data[size - 1 - i] = bitsLow >>> (i * 8)
    data[size - 5 - i] = bitsHigh >>> (i * 8)
  }
  return size
}

// The hash of bytes, as eight 32-bit words.
export function sha256(bytes) {
  const h = new Uint32Array(H0)
  const whole = bytes.length - (bytes.length % 64)
  const source = new DataView(bytes.buffer, bytes.byteOffset, bytes.length)
  for (let at = 0; at < whole; at += 64) compress(h, source, at)
  const data = new Uint8Array(128)
  data.set(bytes.subarray(whole))
  const size = pad(data, bytes.length - whole, bytes.length)
  const view = new DataView(data.buffer)
  for (let at = 0; at < size; at += 64) compress(h, view, at)
  return h
}

// How many zero bits a hash starts with.
export function zeroBits(h) {
  let n = 0
  for (const word of h) {
    if (word !== 0) return n + Math.clz32(word)
    n += 32
  }
  return n
}

const encoder = new TextEncoder()

// Tries numbers a few milliseconds at a time, so the page keeps answering
// while it works. The challenge's whole blocks are hashed once; each try
// hashes only what follows. Resolves to the solution as a string; aborted,
// rejects.
export async function solve(challenge, bits, signal) {
  const prefix = encoder.encode(challenge + ':')
  const whole = prefix.length - (prefix.length % 64)
  const start = new Uint32Array(H0)
  const source = new DataView(prefix.buffer)
  for (let at = 0; at < whole; at += 64) compress(start, source, at)
  const rest = prefix.subarray(whole)
  const data = new Uint8Array(128)
  const view = new DataView(data.buffer)
  const h = new Uint32Array(8)
  for (let n = 0; ; ) {
    const until = performance.now() + 12
    while (performance.now() < until) {
      for (let i = 0; i < 500; i++, n++) {
        const digits = String(n)
        data.set(rest)
        for (let j = 0; j < digits.length; j++) data[rest.length + j] = digits.charCodeAt(j)
        const size = pad(data, rest.length + digits.length, prefix.length + digits.length)
        h.set(start)
        for (let at = 0; at < size; at += 64) compress(h, view, at)
        if (zeroBits(h) >= bits) return digits
      }
    }
    await new Promise((resolve) => setTimeout(resolve, 0))
    if (signal?.aborted) throw new DOMException('aborted', 'AbortError')
  }
}
