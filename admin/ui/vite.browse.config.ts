import { renameSync } from "node:fs";
import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The browsable API's page, built into ../../browse/dist, which Go embeds.
// It is the same React project as the admin, with the same styles; only
// what is drawn differs. Go fills in the page's title and where things
// are, and tells it where its files are with a <base>.
const out = path.resolve(import.meta.dirname, "../../browse/dist");

export default defineConfig({
  plugins: [
    react(),
    {
      // Go looks for index.html, whatever the source page is called.
      name: "index",
      closeBundle: () => renameSync(path.join(out, "browse.html"), path.join(out, "index.html")),
    },
  ],
  base: "./",
  build: {
    outDir: out,
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: { input: path.resolve(import.meta.dirname, "browse.html") },
  },
});
