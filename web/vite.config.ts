import { defineConfig } from "vite";

export default defineConfig({
  build: {
    outDir: "../internal/adapter/web/dist",
    emptyOutDir: true,
    // light-dark() を読めるブラウザに合わせる。古いブラウザ向けに置き換えると、OS の設定でしか明暗が変わらなくなる
    cssTarget: ["chrome123", "edge123", "firefox120", "safari17.5"],
  },
});
