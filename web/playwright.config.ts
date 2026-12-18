import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "e2e",
  outputDir: "test-results/pages",
  use: {
    baseURL: "http://127.0.0.1:28527",
    screenshot: "only-on-failure",
  },
  webServer: {
    // 利用者の保存先を使うと、利用者の動いている atlas を開いて終わる
    command: "test-results/atlas -no-open -dir test-results/data",
    // url で待つと、応答しないプログラムがポートをふさいでいるとき、理由を出さずに止まり続ける
    wait: { stdout: /http:\/\/127\.0\.0\.1:28527/u },
  },
});
