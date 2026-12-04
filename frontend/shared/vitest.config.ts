import { defineConfig } from 'vitest/config'

export default defineConfig({
  test: {
    // the client fires window events and builds FormData
    environment: 'jsdom',
  },
})
