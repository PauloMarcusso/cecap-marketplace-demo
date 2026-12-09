import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from 'vitest/config'
import type { Plugin } from 'vite'
import react from '@vitejs/plugin-react'

// Troca __BUILD_ID__ no dist/sw.js por um hash do conteúdo da build, para que cada
// versão publicada tenha seu próprio cache (e a anterior seja apagada no activate).
function stampServiceWorker(): Plugin {
  let outDir = ''
  let buildId = ''
  return {
    name: 'stamp-service-worker',
    apply: 'build',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
    },
    generateBundle(_, bundle) {
      const hash = createHash('sha256')
      for (const name of Object.keys(bundle).sort()) {
        const out = bundle[name]
        hash.update(name).update(out.type === 'chunk' ? out.code : out.source)
      }
      buildId = hash.digest('hex').slice(0, 12)
    },
    closeBundle() {
      if (!buildId) return // build falhou antes de gerar o bundle
      const file = resolve(outDir, 'sw.js')
      const source = readFileSync(file, 'utf8')
      if (!source.includes('__BUILD_ID__')) throw new Error('public/sw.js perdeu a marca __BUILD_ID__')
      writeFileSync(file, source.replaceAll('__BUILD_ID__', buildId))
    },
  }
}

export default defineConfig({
  plugins: [react(), stampServiceWorker()],
  server: {
    proxy: {
      // API_PORT vem do `make dev` (.env da raiz); sem ele, a porta padrão da API.
      '/api': {
        target: `http://localhost:${process.env.API_PORT ?? 8080}`,
        changeOrigin: true,
        rewrite: p => p.replace(/^\/api/, ''),
      },
      // Prévia do link (/s/:id), sitemap, robots e llms.txt são da API, sem tirar prefixo.
      // '^/s/' não captura outras rotas do app que comecem com "s".
      '^/s/': { target: `http://localhost:${process.env.API_PORT ?? 8080}`, changeOrigin: true },
      '/sitemap.xml': { target: `http://localhost:${process.env.API_PORT ?? 8080}`, changeOrigin: true },
      '/robots.txt': { target: `http://localhost:${process.env.API_PORT ?? 8080}`, changeOrigin: true },
      '/llms.txt': { target: `http://localhost:${process.env.API_PORT ?? 8080}`, changeOrigin: true },
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: './src/test/setup.ts',
  },
})
