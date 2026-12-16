import { defineConfig } from "vite";

// 出力は Go（internal/adapter/web）が embed する。go install で入れた人は Node を持たないので、出力もコミットする。
export default defineConfig({
  build: {
    outDir: "../internal/adapter/web/dist",
    emptyOutDir: true,
  },
});
