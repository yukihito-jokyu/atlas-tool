import { defineConfig } from "vite";

export default defineConfig({
  build: {
    outDir: "../internal/adapter/web/dist",
    emptyOutDir: true,
  },
});
