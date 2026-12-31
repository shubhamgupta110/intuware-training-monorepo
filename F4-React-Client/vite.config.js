import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // The API allows only http://localhost:5173. With strictPort, Vite stops
    // with an error when the port is busy instead of using another one.
    port: 5173,
    strictPort: true,
  },
})
