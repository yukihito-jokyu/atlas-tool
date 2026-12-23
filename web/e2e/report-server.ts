// PR に貼る報告（#9、#94）の、テストで使う文と操作
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ChangesResponse } from "../src/api-types";
import { answerChanges } from "./changes-server";

export const reportHash = "/#/report?project=shop-api";

export const sampleReport = `## 影響の確認（atlas-tool）

\`feature/bulk-discount\` → \`main\`

### 変更した関数 1 件

- \`applyDiscount\`（\`internal/order/price.go\`）

### 届く入口 2 件

- \`POST /orders\`
- \`GET /quotes\`

### 確認する場所 5 件

3 段まで。その先に 2 件

- \`CalcTotal\` · \`internal/order/price.go:11\` で \`applyDiscount\` を呼ぶ · 1 段 · テストあり
- \`Service.PlaceOrder\` · \`internal/order/service.go:23\` で \`CalcTotal\` を呼ぶ · 2 段 · テストあり
- \`Quote\` · \`internal/order/quote.go:41\` で \`CalcTotal\` を呼ぶ · 2 段 · テストなし
- \`OrderHandler.Create\` · \`internal/handler/order.go:20\` で \`Service.PlaceOrder\` を呼ぶ · 入口 \`POST /orders\` · 3 段 · テストなし
- \`QuoteHandler.Get\` · \`internal/handler/quote.go:22\` で \`Quote\` を呼ぶ · 入口 \`GET /quotes\` · 3 段 · テストなし

### 流すテスト 2 ファイル · 3 件

\`\`\`sh
go -C internal/order test -run '^(TestBulkDiscount|TestCalcTotal|TestPlaceOrder)$'
\`\`\`

プロジェクトのフォルダで流します。\`internal/order/price_test.go\`（2 件）、\`internal/order/service_test.go\`（1 件）が対象です。

テストがない 3 か所（3 段まで）は、手で動かして確かめてください。
`;

export function draft(page: Page) {
  return page.getByRole("region", { name: "報告の下書き" });
}

export async function copyReport(page: Page) {
  await page.evaluate(async () => {
    await navigator.clipboard.writeText("押す前から入っていた文");
  });
  await page.getByRole("button", { name: "写す", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toHaveText("PRに貼る報告を写しました");
  return await page.evaluate(async () => await navigator.clipboard.readText());
}

export async function openReport(page: Page, found: ChangesResponse) {
  await answerChanges(page, () => found);
  await page.goto(reportHash);
  await expect(page.getByRole("heading", { name: "PRに貼る報告", level: 1 })).toBeVisible();
}
