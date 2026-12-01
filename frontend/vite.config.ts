import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The production build is written into ../web/dist and embedded in the Go binary.
// In development, Vite proxies /api to the Go server.
export default defineConfig({
  plugins: [react()],
  build: { outDir: "../web/dist", emptyOutDir: true },
  server: { proxy: { "/api": "http://localhost:8080" } },
});
