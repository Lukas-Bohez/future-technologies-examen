import { defineConfig } from "vite";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

// Op GitHub Pages draait de site onder /<repo-naam>/.
export default defineConfig({
  base: process.env.GITHUB_PAGES ? "/future-technologies-examen/" : "/",
  plugins: [{
    name: "babylon-licenties",
    generateBundle() {
      for (const file of ["babylon-LICENSE.md", "babylon-NOTICE.md"]) {
        const fileName = "vendor/" + file;
        this.emitFile({ type: "asset", fileName, source: readFileSync(resolve(import.meta.dirname, fileName)) });
      }
    },
  }],
  build: {
    target: "es2022",
    chunkSizeWarningLimit: 6000,
    rolldownOptions: {
      input: ["index.html", "ocean.html", "bos.html", "hardware.html"]
        .map(page => resolve(import.meta.dirname, page)),
    },
  },
});
