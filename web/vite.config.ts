import { globe } from './globe.mjs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { viteSingleFile } from 'vite-plugin-singlefile'

export default defineConfig({
  base: './',
  server: { proxy: { '/api/': 'http://127.0.0.1:8080' } },
  define: { __GLOBE__: JSON.stringify(globe()) },
  plugins: [
    vue(),
    viteSingleFile(),
    {
      name: 'panel-policy',
      apply: 'build',
      transformIndexHtml: {
        order: 'post',
        handler(html) {
          return html.replace(
            '<head>',
            `<head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; font-src data:; img-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'">`
          )
        },
      },
    },
  ],
})
