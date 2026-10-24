// Packs the emoji the picker offers out of Emojibase's data into
// src/lib/emoji-data.json: only what the picker shows and searches by.
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { pack } from '../src/lib/emojipack.js'

const web = join(dirname(fileURLToPath(import.meta.url)), '..')
const data = (path) => JSON.parse(readFileSync(join(web, 'node_modules', 'emojibase-data', path), 'utf8'))

const packed = pack(data('zh/data.json'), data('zh/messages.json'), data('en/shortcodes/github.json'))
writeFileSync(join(web, 'src', 'lib', 'emoji-data.json'), JSON.stringify(packed))
