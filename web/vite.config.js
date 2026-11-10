import { writeFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { svelteTesting } from '@testing-library/svelte/vite'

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
  // svelteTesting only acts under Vitest: it picks Svelte's browser build and
  // unmounts components between tests.
  plugins: [svelte(), svelteTesting(), keepDist],
  build: {
    target: 'es2022',
    manifest: true,
    rollupOptions: { output: { manualChunks(id, { getModuleInfo }) {
      // Keep icon helpers shared, but load page-only icons as one deferred
      // chunk rather than dozens of tiny requests or part of the startup core.
      if (id.includes('/@lucide/svelte/')) {
        if (!id.includes('/icons/')) return 'core'
        const reachesEntry = (moduleId, seen = new Set()) => {
          if (seen.has(moduleId)) return false
          seen.add(moduleId)
          const info = getModuleInfo(moduleId)
          return !!info && (info.isEntry || info.importers.some((parent) => reachesEntry(parent, seen)))
        }
        return reachesEntry(id) ? 'core' : 'icons-lazy'
      }
      // Share the Svelte runtime and startup utilities across lazy pages.
      if (/node_modules\/(?:\.pnpm\/)?(?:svelte|@sveltejs)[^/]*\//.test(id) ||
          /\/src\/lib\/(?:api|router\.svelte|session\.svelte|embeds|linkcards)\.js$/.test(id) ||
          id.endsWith('/components/AgentAvatar.svelte')) return 'core'
    } } },
  },
  test: { environment: 'jsdom', include: ['src/**/*.test.js'], restoreMocks: true },
  server: {
    proxy: { '/api': backend, '/mcp': backend, '/openapi.json': backend, '/docs': backend },
  },
})
