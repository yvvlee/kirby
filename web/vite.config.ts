import { fileURLToPath, URL } from 'node:url'
import { readFileSync } from 'node:fs'

import { defineConfig } from 'vite'
import type { Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import compression from 'vite-plugin-compression'

const storageBucket = process.env.KIRBY_DEV_S3_BUCKET || 'kirby'
const apiTarget = process.env.KIRBY_DEV_API_TARGET || 'http://127.0.0.1:8000'

const monacoNlsPath = fileURLToPath(
  new URL('./node_modules/monaco-editor/esm/vs/nls/lang/zh-cn.js', import.meta.url),
)
const monacoNlsSource = readFileSync(monacoNlsPath, 'utf8')
const monacoNlsMatch = monacoNlsSource.match(
  /globalThis\._VSCODE_NLS_MESSAGES=(\[[\s\S]*?\]);\s*globalThis\._VSCODE_NLS_LANGUAGE=/,
)
if (!monacoNlsMatch) throw new Error('Could not read Monaco Chinese NLS messages')
const monacoZhMessages = JSON.parse(monacoNlsMatch[1]) as string[]

function isolateMonacoLocale(): Plugin {
  return {
    name: 'kirby-monaco-locale-graph',
    enforce: 'pre',
    resolveId(source, importer) {
      if (!importer?.includes('/node_modules/monaco-editor/esm/vs/')) return null
      const locale = importer.match(/[?&]kirbyLocale=(zh-CN|en-US)/)?.[1]
      if (!locale) return null
      if (!source.startsWith('.') && !source.startsWith('monaco-editor/')) return null
      if (/[?&]kirbyLocale=/.test(source)) return null
      const separator = source.includes('?') ? '&' : '?'
      return this.resolve(
        `${source}${separator}kirbyLocale=${locale}`,
        importer,
        { skipSelf: true },
      )
    },
    transform(code, id) {
      if (!id.includes('/node_modules/monaco-editor/esm/vs/nls.js?')) return null
      const locale = id.match(/[?&]kirbyLocale=(zh-CN|en-US)/)?.[1]
      if (!locale) return null
      const messages = locale === 'zh-CN' ? JSON.stringify(monacoZhMessages) : 'undefined'
      const language = JSON.stringify(locale === 'zh-CN' ? 'zh-cn' : 'en')
      return code
        .replace('return globalThis._VSCODE_NLS_MESSAGES;', `return ${messages};`)
        .replace('return globalThis._VSCODE_NLS_LANGUAGE;', `return ${language};`)
    },
  }
}

function manualChunks(id: string): string | undefined {
  if (!id.includes('node_modules')) return undefined
  if (
    id.includes('/node_modules/react/') ||
    id.includes('/node_modules/react-dom/') ||
    id.includes('/node_modules/react-router-dom/') ||
    id.includes('/node_modules/react-router/') ||
    id.includes('/node_modules/scheduler/')
  ) {
    return 'react-vendor'
  }
  if (id.includes('/node_modules/@tanstack/react-query/') || id.includes('/node_modules/@tanstack/query-core/')) {
    return 'query-vendor'
  }
  return undefined
}

export default defineConfig({
  plugins: [
    isolateMonacoLocale(),
    react(),
    compression({
      algorithm: 'gzip',
      threshold: 1024,
      filter: /\.(js|mjs|json|css|html|svg)$/i,
      deleteOriginFile: false,
    }),
  ],
  build: {
    rollupOptions: {
      output: {
        manualChunks,
      },
    },
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    host: '0.0.0.0',
    port: 15173,
    proxy: {
      [`/${storageBucket}`]: {
        target: apiTarget,
        changeOrigin: false,
      },
      '/api': {
        target: apiTarget,
        // Keep the browser Host so the backend's same-origin check matches Origin.
        changeOrigin: false,
      },
    },
  },
  preview: {
    host: '0.0.0.0',
    port: 15174,
  },
})
