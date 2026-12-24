import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "e2e",
  // lint が ./fixtures の test を使うかを検査するのは .ts だけなので、ほかの拡張子はテストとして集めない
  testMatch: "**/*.test.ts",
  outputDir: "test-results/pages",
  use: {
    baseURL: "http://127.0.0.1:28527",
    screenshot: "only-on-failure",
    // 時間切れのとき、どの操作で止まったかを残す。画面の写し（snapshots、screenshots）も残すと、全体が 5 割ほど遅くなった
    trace: { mode: "retain-on-failure", screenshots: false, snapshots: false, sources: false },
  },
  webServer: {
    // 利用者の保存先を使うと、利用者の動いている atlas を開いて終わる
    command: "test-results/atlas -no-open -dir test-results/data",
    // url で待つと、応答しないプログラムがポートをふさいでいるとき、理由を出さずに止まり続ける
    wait: { stdout: /http:\/\/127\.0\.0\.1:28527/u },
  },
});
