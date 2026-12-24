import { test as base } from "@playwright/test";
import type { Page } from "@playwright/test";

export { expect } from "@playwright/test";
export type { Page } from "@playwright/test";

// CI でまれに、理由の出ないまま時間切れになる（#273）。ページが落ちた、閉じた、ブラウザとの接続が切れた、を起きた時点で出す。
// 時間切れの後の片付けで閉じたものと分けられるよう、テストの始まりからの時間を付け、片付けに入った後は出さない
export const test = base.extend({
  context: async ({ context }, provide, testInfo) => {
    const started = Date.now();
    let tearingDown = false;
    const report = (event: string) => {
      if (!tearingDown) {
        // oxlint-disable-next-line no-console -- テストの標準エラー出力は、CI の記録に出る
        console.error(`[e2e] ${Date.now() - started}ms ${event}: ${testInfo.titlePath.join(" › ")}`);
      }
    };
    const watch = (page: Page) => {
      page.on("crash", () => report(`ページが落ちた ${page.url()}`));
      page.on("close", () => report(`ページが閉じた ${page.url()}`));
    };
    const disconnected = () => report("ブラウザとの接続が切れた");
    for (const page of context.pages()) {
      watch(page);
    }
    context.on("page", watch);
    context.browser()?.on("disconnected", disconnected);
    await provide(context);
    tearingDown = true;
    context.browser()?.off("disconnected", disconnected);
  },
});
