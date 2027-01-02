// Vite builds the UI into web/dist, which the Go binary embeds (web/web.go).
//
//   npm run dev     the development server on http://localhost:5173, which
//                   proxies /v1 to a running `baton serve` (BATON_DEV_API,
//                   default http://localhost:8080); start the server with
//                   --dev-origin http://localhost:5173 so that its same-origin
//                   check accepts the page's writes.
//   npm run build   web/dist, then scripts/check-bundle.mjs.
//
// web/dist/.keep is tracked so that a Go build without a UI build still
// compiles; the build empties dist and writes .keep back.
import { writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import react from '@vitejs/plugin-react'
import type { HtmlTagDescriptor } from 'vite'
import { defineConfig } from 'vitest/config'

const keep = fileURLToPath(new URL('./dist/.keep', import.meta.url))

// The upright font files index.html preloads (look step plan, section 3),
// by their names in src/fonts; the build gives each a hashed name. A font
// preload needs crossorigin, even from the page's own origin.
const preloadFonts = ['nunito-sans-latin.woff2', 'jetbrains-mono-latin.woff2']

export default defineConfig({
  plugins: [
    react(),
    {
      name: 'baton-keep-dist',
      apply: 'build',
      closeBundle() {
        writeFileSync(keep, '')
      },
    },
    {
      name: 'baton-preload-fonts',
      apply: 'build',
      transformIndexHtml: {
        order: 'post',
        handler(_html, ctx) {
          const assets = Object.values(ctx.bundle ?? {}).filter((a) => a.type === 'asset')
          return preloadFonts.map((name): HtmlTagDescriptor => {
            const a = assets.find((x) => x.names.includes(name))
            if (!a) throw new Error(`baton-preload-fonts: the build has no ${name} to preload`)
            return { tag: 'link', attrs: { rel: 'preload', href: `/${a.fileName}`, as: 'font', type: 'font/woff2', crossorigin: true }, injectTo: 'head' }
          })
        },
      },
    },
  ],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // Every asset is a file of its own: nothing is inlined into the page.
    assetsInlineLimit: 0,
    // Browsers Baton supports have modulepreload; the polyfill is not needed.
    modulePreload: { polyfill: false },
    sourcemap: false,
    target: 'es2022',
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/v1': { target: process.env.BATON_DEV_API ?? 'http://localhost:8080' },
    },
  },
  test: {
    include: ['src/**/*.test.ts', 'src/**/*.test.tsx', 'scripts/**/*.test.mjs'],
    environment: 'node',
    // For a test that hangs: a loaded computer takes more than the usual 5 s
    // for one that needs 0.2 s alone.
    testTimeout: 20_000,
  },
})
