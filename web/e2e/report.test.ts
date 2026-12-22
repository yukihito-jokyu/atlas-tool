// REP-01、REP-03。PR に貼る報告（#9）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ChangesResponse } from "../src/api-types";
import {
  answerChanges,
  brokenIn,
  changeRows,
  changesIn,
  commitLength,
  madePlace,
  openChanges,
  sampleChanges,
  sampleRows,
  worktreeChanges,
  worktreeHash,
} from "./changes-server";
import { fileRows, priceTest } from "./diff-server";
import { textProblemsIn } from "./overlaps";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const narrow = 390;
const manyTests = 40;
// 下書きの項目のうち、CalcTotal の番号。前に、変更した関数と届く入口がある
const calcTotalItem = 3;
const reportHash = "/#/report?project=shop-api";

const sampleReport = `## 影響の確認（atlas-tool）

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

// GitHub の Markdown で、表や HTML、強調、リンクになりうる記号を含む名前と場所
const oddFile = "pkg/a|b/`x`<y>.go";
const oddChanges: ChangesResponse = {
  ...sampleChanges,
  branch: "fix/*a*_b_",
  functions: [
    { file: oddFile, functions: [{ id: 0, name: "List[T].Get", status: "added", line: 3 }] },
    {
      file: "a/@me.go",
      functions: [
        { id: 1, name: "Move", status: "deleted", oldLine: 3, otherFile: "b/www.x.com.go" },
        { id: 2, name: "New", status: "modified", oldName: "Old_<x>", line: 5, oldLine: 5 },
      ],
    },
    { file: "b/www.x.com.go", functions: [{ id: 3, name: "Move", status: "added", line: 1, otherFile: "a/@me.go" }] },
  ],
  places: [
    madePlace("``Odd``", {
      calls: [{ file: oddFile, line: 7, name: "<script>" }],
      entries: [0],
    }),
  ],
  deeper: 0,
  counts: { changed: 3, impacts: 1, untested: 1, entries: 1 },
  entries: [{ method: "GET", path: "/a|b/#x", file: "main.go", line: 1, before: true }],
  tests: [{ file: oddFile, line: 1, name: "TestX" }],
  testRun: "go -C 'pkg/a|b' test -run '^TestX$' # ```",
};

function draft(page: Page) {
  return page.getByRole("region", { name: "報告の下書き" });
}

async function copyReport(page: Page) {
  await page.evaluate(async () => {
    await navigator.clipboard.writeText("押す前から入っていた文");
  });
  await page.getByRole("button", { name: "写す", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toHaveText("PRに貼る報告を写しました");
  return await page.evaluate(async () => await navigator.clipboard.readText());
}

async function openReport(page: Page, found: ChangesResponse) {
  await answerChanges(page, () => found);
  await page.goto(reportHash);
  await expect(page.getByRole("heading", { name: "PRに貼る報告", level: 1 })).toBeVisible();
}

test("変更の確認から、同じブランチと深さのまま開き、戻れる", async ({ page }) => {
  const asked = await answerChanges(page, () => sampleChanges);
  await page.goto("/#/diff?project=shop-api&branch=feature%2Fbulk-discount&base=main&depth=all");
  await page.getByRole("link", { name: "PRに貼る報告を作る" }).click();

  await expect(page.getByRole("heading", { name: "PRに貼る報告", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/report?project=shop-api&branch=feature%2Fbulk-discount&base=main&depth=all");
  // 報告は変更の確認から開くので、メニューでは変更の確認にいる
  await expect(page.getByRole("navigation", { name: "機能" }).locator("[aria-current=page]")).toHaveAttribute(
    "aria-label",
    "変更の確認",
  );
  await expect(draft(page)).toContainText("影響の確認（atlas-tool）");
  expect(asked.findLast((line) => line.startsWith("GET"))).toBe("GET all feature/bulk-discount → main");

  await page.getByRole("link", { name: "変更の確認へ戻る" }).click();
  await expect(page.getByRole("heading", { name: "変更の確認", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/diff?project=shop-api&branch=feature%2Fbulk-discount&base=main&depth=all");
});

test("変更した関数、届く入口、確認する場所、流すテストを Markdown にして写し、下書きにも同じ文を出す", async ({
  page,
}) => {
  await openReport(page, sampleChanges);

  expect(await copyReport(page)).toBe(sampleReport);
  // 書いた人のフォルダの場所は、読む人に要らないので書かない
  expect(sampleReport).not.toContain("/Users/me");
  await expect(draft(page).locator("h2, h3")).toHaveText([
    "影響の確認（atlas-tool）",
    "変更した関数 1 件",
    "届く入口 2 件",
    "確認する場所 5 件",
    "流すテスト 2 ファイル · 3 件",
  ]);
  await expect(draft(page).locator("li").nth(calcTotalItem)).toHaveText(
    "CalcTotal · internal/order/price.go:11 で applyDiscount を呼ぶ · 1 段 · テストあり",
  );
  await expect(draft(page).locator("pre")).toHaveText(sampleChanges.testRun);
});

test("名前と場所の記号は、コードの書式に入れ、GitHub が表、HTML、強調として読まない", async ({ page }) => {
  await openReport(page, oddChanges);
  const copied = await copyReport(page);

  expect(copied).toContain("`fix/*a*_b_` → `main`");
  // 移した関数は、前と後のファイルに 1 行ずつ出すが、数は「変更の確認」と同じにする
  expect(copied).toContain(
    [
      "### 変更した関数 3 件",
      "",
      "- `List[T].Get`（``pkg/a|b/`x`<y>.go``、追加）",
      "- `Move`（`a/@me.go`、`b/www.x.com.go` へ移した）",
      "- `New`（`a/@me.go`、`Old_<x>` から変更）",
      "- `Move`（`b/www.x.com.go`、`a/@me.go` から移した）",
    ].join("\n"),
  );
  expect(copied).toContain("- `GET /a|b/#x`（変える前の登録）");
  expect(copied).toContain(
    "- ``` ``Odd`` ``` · ``pkg/a|b/`x`<y>.go:7`` で `<script>` を呼ぶ · 入口 `GET /a|b/#x`（変える前の登録） · 1 段 · テストなし",
  );
  expect(copied).toContain("````sh\ngo -C 'pkg/a|b' test -run '^TestX$' # ```\n````");
  await expect(draft(page).locator("code").filter({ hasText: "Odd" })).toHaveText("``Odd``");
  await expect(draft(page).locator("li").nth(0)).toHaveText(`List[T].Get（${oddFile}、追加）`);
});

test("作業中の変更は、開く前に編集していても、変更の確認で出した結果を報告にする", async ({ page }) => {
  const state = { isEdited: false };
  const asked = await answerChanges(page, (_, { head }) =>
    state.isEdited && head === ""
      ? worktreeChanges(changesIn("notAnalyzed", { headCommit: "c".repeat(commitLength) }))
      : worktreeChanges(),
  );
  await page.goto(worktreeHash);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  state.isEdited = true;
  await page.getByRole("link", { name: "PRに貼る報告を作る" }).click();
  await expect(draft(page)).toContainText("applyDiscount");
  expect(await copyReport(page)).toContain("- `applyDiscount`（`internal/order/price.go`）");
  expect(asked).toStrictEqual(["GET 3 作業中", "GET 3 作業中 b a"]);

  // 戻った先では、今の中身を調べる
  await page.getByRole("link", { name: "変更の確認へ戻る" }).click();
  expect(new URL(page.url()).hash).toBe("#/diff?project=shop-api&worktree=1");
});

test("作業中の変更で、比べた結果がもうなければ、報告の画面でも今の中身で調べ直せる", async ({ page }) => {
  const asked = await answerChanges(page, (_, { head }) =>
    head === ""
      ? worktreeChanges(changesIn("notAnalyzed", { headCommit: "c".repeat(commitLength) }))
      : worktreeChanges(changesIn("failed", { problem: "worktreeMoved", baseCommit: "", headCommit: "" })),
  );
  const ofReport = `#/report?project=shop-api&worktree=1&baseCommit=${"b".repeat(commitLength)}`;
  await page.goto(`/${ofReport}&headCommit=${"a".repeat(commitLength)}`);
  await expect(page.getByRole("alert")).toContainText("「調べ直す」を押すと、今の中身で比べます");

  asked.length = 0;
  await page.getByRole("button", { name: "調べ直す" }).click();
  await expect.poll(() => asked).toStrictEqual(["GET 3 作業中", "POST 作業中"]);
  expect(new URL(page.url()).hash).toBe("#/report?project=shop-api&worktree=1");
});

test("URL の比べたコミットが壊れているか、片方しかなければ、両方を無視して今の中身を読む", async ({ page }) => {
  const asked = await answerChanges(page, () => worktreeChanges());
  const head = `headCommit=${"a".repeat(commitLength)}`;
  for (const commits of [
    head,
    "baseCommit=deadbeef&headCommit=cafebabe",
    `baseCommit=${"b".repeat(commitLength)}x&${head}`,
  ]) {
    // # の後ろだけを変えても開き直さないので、別のページから開く
    await page.goto("about:blank");
    asked.length = 0;
    await page.goto(`/#/report?project=shop-api&worktree=1&${commits}`);
    await expect(draft(page)).toContainText("applyDiscount");
    expect(asked).toStrictEqual(["GET 3 作業中"]);
  }
});

test("左で選んだファイルは、報告を作るときも、変更の確認へ戻るときも引き継ぐ", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const file = `file=${encodeURIComponent(priceTest)}`;
  await page.goto("/#/diff?project=shop-api");
  await fileRows(page).filter({ hasText: "price_test.go" }).click();
  await expect(page.getByRole("link", { name: "PRに貼る報告を作る" })).toHaveAttribute(
    "href",
    `#/report?project=shop-api&${file}`,
  );

  await page.goto(reportHash);
  await fileRows(page).filter({ hasText: "price_test.go" }).click();
  await expect(page.getByRole("link", { name: "変更の確認へ戻る" })).toHaveAttribute(
    "href",
    `#/diff?project=shop-api&${file}`,
  );
});

test("ほかのブランチを調べたときは、テストを流す前に切り替えることも書く", async ({ page }) => {
  await openReport(page, { ...sampleChanges, current: false });
  const said =
    "`feature/bulk-discount` に切り替えてから、プロジェクトのフォルダで流します。`internal/order/price_test.go`（2 件）、`internal/order/service_test.go`（1 件）が対象です。";

  expect(await copyReport(page)).toContain(`\n\n${said}\n\n`);
  await expect(draft(page).locator("p").filter({ hasText: "に切り替えてから" })).toHaveText(said.replaceAll("`", ""));
});

test("変える前と後のどちらでも読めなかったパッケージは、変更の確認と同じく 1 件と数える", async ({ page }) => {
  await openReport(page, { ...sampleChanges, unreadable: [brokenIn("before"), brokenIn("after")] });

  expect(await copyReport(page)).toContain(
    "\n\n読めなかったパッケージが 1 件あり、影響を見落としているかもしれません。\n\n",
  );
});

test("変更した関数がなければ、報告の代わりに理由を出し、写せない", async ({ page }) => {
  await openChanges(page, changesIn("analyzed"));
  await expect(page.getByRole("link", { name: "PRに貼る報告を作る" })).toHaveCount(0);

  await page.goto(reportHash);
  await expect(page.locator(".state-view")).toBeVisible();
  await expect(draft(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "写す", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "変更の確認へ戻る" })).toBeVisible();
});

test.describe(() => {
  test.use({ viewport: { width: narrow, height: 900 } });

  test("幅 390px でも、長い名前とコマンドが重ならず、はみ出さない", async ({ page }) => {
    const folder = "internal/payments/providers/external-provider-of-the-old-and-the-new-payment-service";
    await openReport(page, {
      ...oddChanges,
      tests: [{ file: `${folder}/charge_test.go`, line: 1, name: "TestCharge" }],
      testRun: `go -C ${folder} test -run '^(${Array.from({ length: manyTests }, (_, i) => `TestCharge${i}`).join("|")})$'`,
    });
    await expect(draft(page)).toBeVisible();

    const sticks = await draft(page).evaluate((box) => box.scrollWidth - box.clientWidth);
    expect(sticks).toBe(0);
    const { problems } = await textProblemsIn(page, ".report");
    expect(problems).toStrictEqual([]);
  });
});
