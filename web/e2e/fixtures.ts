import { test as base } from "@playwright/test";
import type { Page } from "@playwright/test";

export { expect } from "@playwright/test";
export type { Page } from "@playwright/test";

// CI でまれに、理由の出ないまま時間切れになる（#273）。ページが落ちた、閉じた、ブラウザとの接続が切れた、を起きた時点で出す。
// 時間切れの後の片付けで落ちたものと分けられるよう、テストの始まりからの時間と、片付けの途中かを付ける。
// 片付けではページを毎回閉じるので、片付けの途中で閉じたことは出さない
function print(line: string) {
  // oxlint-disable-next-line no-console -- テストの標準エラー出力は、CI の記録と trace に入る
  console.error(`[e2e] ${line}`);
}

function disconnected() {
  print(`${new Date().toISOString()} ブラウザとの接続が切れた`);
}

export const test = base.extend<object, object>({
  browser: [
    async ({ browser }, provide) => {
      browser.on("disconnected", disconnected);
      await provide(browser);
      browser.off("disconnected", disconnected);
    },
    { scope: "worker" },
  ],
  context: async ({ context }, provide, testInfo) => {
    const started = Date.now();
    let tearingDown = false;
    const report = (event: string) => {
      const phase = tearingDown ? "片付けの途中で" : "";
      print(`${Date.now() - started}ms ${phase}${event}: ${testInfo.titlePath.join(" › ")}`);
    };
    const watch = (page: Page) => {
      page.on("crash", () => report(`ページが落ちた ${page.url()}`));
      page.on("close", () => {
        if (!tearingDown) {
          report(`ページが閉じた ${page.url()}`);
        }
      });
    };
    for (const page of context.pages()) {
      watch(page);
    }
    context.on("page", watch);
    await provide(context);
    tearingDown = true;
  },
});
