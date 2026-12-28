import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

// The window may load only what comes with the app. Even a mistake in the interface could
// not send anything elsewhere: there is no connection, form or picture to another server.
const policy = [
  "default-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data:",
  "font-src 'self' data:",
  "connect-src 'self'",
  "frame-src 'self'",
  "form-action 'none'",
  "object-src 'none'",
  "base-uri 'none'",
].join('; ')

const contentPolicy: Plugin = {
  name: 'content-policy',
  apply: 'build', // the development server needs inline scripts
  transformIndexHtml: () => [{ tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content: policy }, injectTo: 'head-prepend' }],
}

export default defineConfig({
  plugins: [react(), tailwindcss(), contentPolicy],
  // Safari of macOS 13 is the oldest web view the app has to run in.
  build: {
    target: ['safari16', 'chrome111'],
    chunkSizeWarningLimit: 1200,
    // The logos of the places stay files, loaded when their row shows, not text inside the script.
    assetsInlineLimit: (file) => (file.includes('/directories/icons/') ? false : undefined),
  },
  // The invented data for "npm run mock" includes the real list of directories.
  server: { fs: { allow: ['..'] } },
  test: { environment: 'jsdom', setupFiles: './src/test-setup.ts', css: false },
})
