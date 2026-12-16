import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "e2e",
  outputDir: "test-results/pages",
  use: {
    baseURL: "http://127.0.0.1:28527",
    screenshot: "only-on-failure",
  },
  webServer: {
    command: "test-results/atlas",
    // url や port で待つと、先に動いていた別の atlas を開くことがある。起動した atlas が待ち受けを始めて出す行を待つ
    wait: { stdout: /http:\/\/127\.0\.0\.1:28527/u },
  },
});
