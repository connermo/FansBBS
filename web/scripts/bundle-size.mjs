// Measure emitted code, without network requests or new dependencies.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { resolve, join } from 'node:path'
import { gzipSync } from 'node:zlib'

const root = resolve(process.argv[2] || new URL('../dist/', import.meta.url).pathname)
const manifest = JSON.parse(readFileSync(join(root, '.vite/manifest.json'), 'utf8'))
const visited = new Set()
function visit(key) {
  if (visited.has(key)) return
  visited.add(key)
  for (const dependency of manifest[key].imports || []) visit(dependency)
}
for (const [key, value] of Object.entries(manifest)) if (value.isEntry) visit(key)
const initial = [...visited].map((key) => join(root, manifest[key].file)).filter((file) => file.endsWith('.js'))
function walk(path) {
  return readdirSync(path).flatMap((name) => {
    const file = join(path, name)
    return statSync(file).isDirectory() ? walk(file) : file.endsWith('.js') ? [file] : []
  })
}
function measure(files) {
  return files.reduce((out, file) => {
    const data = readFileSync(file)
    out.bytes += data.length
    out.gzipBytes += gzipSync(data, { level: 9 }).length
    return out
  }, { chunks: files.length, bytes: 0, gzipBytes: 0 })
}
const result = { initialStaticJS: measure(initial), allJS: measure(walk(root)) }
console.log(JSON.stringify(result, null, 2))
// Optional CI budget, in bytes. Dynamic page loads are deliberately excluded.
if (process.env.MAX_ENTRY_GZIP_BYTES && result.initialStaticJS.gzipBytes > Number(process.env.MAX_ENTRY_GZIP_BYTES)) {
  console.error('Entry JavaScript exceeds MAX_ENTRY_GZIP_BYTES')
  process.exitCode = 1
}
