import { defineConfig } from "vite";

// Op GitHub Pages draait de site onder /<repo-naam>/.
export default defineConfig({
  base: process.env.GITHUB_PAGES ? "/future-technologies-examen/" : "/",
  build: { target: "es2022", chunkSizeWarningLimit: 6000 },
});
