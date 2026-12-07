import { defineConfig } from "vite";
import { resolve } from "node:path";

// Op GitHub Pages draait de site onder /<repo-naam>/.
export default defineConfig({
  base: process.env.GITHUB_PAGES ? "/future-technologies-examen/" : "/",
  build: {
    target: "es2022",
    chunkSizeWarningLimit: 6000,
    rolldownOptions: {
      input: ["index.html", "ocean.html", "bos.html", "hardware.html"]
        .map(page => resolve(import.meta.dirname, page)),
    },
  },
});
