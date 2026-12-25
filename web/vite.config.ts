import { defineConfig } from 'vite'
// assetsInlineLimit 0: fonts stay real files so the server's CSP can forbid data: URLs.
export default defineConfig({ build: { assetsInlineLimit: 0 }, server: { port: 3157, proxy: { '/api': 'http://localhost:3156' } } })
