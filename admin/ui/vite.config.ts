import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The pages (the admin and the browsable API) are built into ../dist,
// which Go embeds. Addresses are relative
// so that the site can be served at any path; Go tells the page where.
//
// `npm run dev` serves the pages alone and sends API calls to a gorf
// project on GORF_ADMIN (http://localhost:8080/admin unless set).
const backend = process.env.GORF_ADMIN ?? "http://localhost:8080/admin";

export default defineConfig({
  plugins: [react()],
  base: "./",
  build: {
    outDir: "../dist",
    emptyOutDir: true,
    sourcemap: false,
    // Two pages share what they have in common: the admin, and the
    // browsable API the admin comes with.
    rollupOptions: { input: ["index.html", "browse.html"] },
  },
  server: {
    proxy: {
      "/api": { target: backend, changeOrigin: true, rewrite: (path) => new URL(backend).pathname + path },
    },
  },
});
