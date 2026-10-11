import { writeFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// The Go binary embeds dist/, which must exist in a fresh checkout. The build
// empties the directory, so the placeholder that git tracks is put back.
const keepDist = {
  name: 'keep-dist',
  closeBundle() {
    writeFileSync(new URL('./dist/.gitkeep', import.meta.url), '')
  },
}

const backend = process.env.FANSBBS_API ?? 'http://localhost:8080'

export default defineConfig({
  plugins: [svelte(), keepDist],
  build: { target: 'es2022' },
  server: {
    proxy: { '/api': backend, '/mcp': backend, '/openapi.json': backend, '/docs': backend },
  },
})
