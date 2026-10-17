// Copies the icons a forum may show out of their packages into public/icons,
// one small SVG each, so that a page fetches only those it shows: Lucide's
// as lucide/<name>.svg, Simple Icons' brands as brand/<slug>.svg. index.json
// is what the picker in the admin pages searches.
import { mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const web = join(dirname(fileURLToPath(import.meta.url)), '..')
const out = join(web, 'public', 'icons')
const lucide = join(web, 'node_modules', 'lucide-static')
const brands = join(web, 'node_modules', 'simple-icons')

rmSync(out, { recursive: true, force: true })
mkdirSync(join(out, 'lucide'), { recursive: true })
mkdirSync(join(out, 'brand'), { recursive: true })

// Only the drawing is kept: no comments, classes, titles or line breaks.
const squeeze = (svg) =>
  svg
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<title>[\s\S]*?<\/title>/g, '')
    .replace(/\s(class|role)="[^"]*"/g, '')
    .replace(/\s+/g, ' ')
    .replace(/> </g, '><')
    .trim()

const tags = JSON.parse(readFileSync(join(lucide, 'tags.json'), 'utf8'))
const lucideIndex = []
for (const file of readdirSync(join(lucide, 'icons')).sort()) {
  if (!file.endsWith('.svg')) continue
  const name = file.slice(0, -4)
  writeFileSync(join(out, 'lucide', file), squeeze(readFileSync(join(lucide, 'icons', file), 'utf8')))
  lucideIndex.push([name, (tags[name] ?? []).join(' ')])
}

const brandIndex = []
for (const icon of JSON.parse(readFileSync(join(brands, 'data', 'simple-icons.json'), 'utf8'))) {
  const slug = icon.slug
  const svg = readFileSync(join(brands, 'icons', slug + '.svg'), 'utf8')
  writeFileSync(join(out, 'brand', slug + '.svg'), squeeze(svg))
  const aka = [...(icon.aliases?.aka ?? []), ...Object.values(icon.aliases?.loc ?? {})]
  brandIndex.push([slug, icon.title, icon.hex, aka.join(' ')])
}

writeFileSync(join(out, 'index.json'), JSON.stringify({ lucide: lucideIndex, brand: brandIndex }))
console.log(`icons: ${lucideIndex.length} from Lucide, ${brandIndex.length} brands`)
