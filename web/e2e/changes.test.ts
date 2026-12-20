// DIF-07、DIF-08。「変更の確認」の数と一覧
import { expect, test } from "@playwright/test";

import {
  branchButton,
  changeCounts,
  changePlaces,
  changeRows,
  changesHash,
  changesIn,
  changesOf,
  madePlace,
  openChanges,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { hashParams } from "./file-map-helpers";
import { textProblemsIn } from "./overlaps";

const manyLines = 30;
const firstLine = 2;
const longRows = 2;
// 一覧と数の文字が、比べる中に入っていると言える数
const leastTexts = 30;
const manyEntries = 300;
const firstEntries = 5;

test("DIF-07、DIF-08。比べたブランチ、4 つの数、確認する場所を、画面案と同じに出す", async ({ page }) => {
  await openChanges(page);

  await expect(branchButton(page)).toHaveText("feature/bulk-discount → main");
  await expect(page.locator(".changes-commits")).toHaveText("3件のコミット · 12月7日(月)");
  await expect(changeCounts(page).locator(":scope > li")).toHaveText([
    "変更した関数1",
    "影響する関数53 段まで",
    "テストがない33 段まで",
    "届く入口2POST /ordersGET /quotes",
  ]);
  await expect(changeRows(page)).toHaveText([
    "CalcTotalinternal/order/price.go:11 で applyDiscount を呼ぶ1 段テストあり",
    "Service.PlaceOrderinternal/order/service.go:23 で CalcTotal を呼ぶ2 段テストあり",
    "Quoteinternal/order/quote.go:41 で CalcTotal を呼ぶ2 段テストなし",
    "OrderHandler.Createinternal/handler/order.go:20 · 入口 POST /orders3 段テストなし",
    "QuoteHandler.Getinternal/handler/quote.go:22 · 入口 GET /quotes3 段テストなし",
  ]);
  await expect(changePlaces(page).locator(".place-count")).toHaveText("5 件 · 3 段まで。その先に 2 件");
});

test("DIF-08。関数の名前から、「つながり」の関数の単位へ移り、戻れる", async ({ page }) => {
  await openChanges(page);

  await changePlaces(page).getByRole("link", { name: "Service.PlaceOrder" }).click();

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("Service.PlaceOrder");
  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    unit: "function",
    file: "internal/order/service.go",
    function: "(*shop-api/internal/order.Service).PlaceOrder",
    line: "18",
  });

  await page.goBack();
  await expect(changeRows(page)).toHaveCount(sampleRows);
});

test("キーボードだけで、深さのメニューから一覧の関数へ移り、開ける", async ({ page }) => {
  await openChanges(page);

  await page.getByRole("button", { name: "たどる深さ 3 段まで" }).focus();
  await page.keyboard.press("Tab");
  await expect(changePlaces(page).getByRole("link", { name: "CalcTotal" })).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");

  await expect.poll(() => hashParams(page).line).toBe("18");
});

test("左のメニューから、開いているプロジェクトの「変更の確認」へ移る", async ({ page }) => {
  await openChanges(page);
  const menu = page.getByRole("navigation", { name: "機能" });

  await menu.getByRole("link", { name: "つながり" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await menu.getByRole("link", { name: "変更の確認" }).click();

  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(new URL(page.url()).hash).toBe(new URL(changesHash, page.url()).hash);
});

test("呼んでいる行が多ければ、初めの 1 行と残りの数を出し、残りは行にマウスを乗せると出す", async ({ page }) => {
  const calls = Array.from({ length: manyLines }, (_, i) => ({ file: "m/m.go", line: firstLine + i, name: "Changed" }));
  await openChanges(page, changesOf([madePlace("Use", { calls })]));

  await expect(changeRows(page)).toContainText("m/m.go:2 で Changed を呼ぶ ほか 29 行");
  const all = /m\/m\.go:2 で Changed、.*m\/m\.go:31 で Changed$/u;
  await expect(changeRows(page)).toHaveAttribute("title", all);
  // 支援技術には、名前の説明として伝える
  await expect(changeRows(page).getByRole("link")).toHaveAccessibleDescription(all);
});

test("変える前のコードで見つけた場所と入口は、今のものと見分けられるように出す", async ({ page }) => {
  const entry = { method: "GET", path: "/old", file: "main.go", line: 3, before: true };
  await openChanges(
    page,
    changesOf([madePlace("Use", { before: true }), madePlace("Handle", { entries: [0] })], { entries: [entry] }),
  );

  await expect(changeRows(page)).toContainText([
    "変える前は m/m.go:2 で Changed を呼んでいた",
    "m/m.go:2 · 入口 GET /old（変える前の登録）",
  ]);
  await expect(changePlaces(page).getByText("今は呼んでいないことがあります")).toBeVisible();
  await expect(changeCounts(page)).toContainText("GET /old（変える前の登録）");
});

test("届く入口が多ければ、初めの 5 つを出し、ボタンで残りを出す", async ({ page }) => {
  const entries = Array.from({ length: manyEntries }, (_, i) => ({
    method: "GET",
    path: `/p${i}`,
    file: "main.go",
    line: i + 1,
    before: false,
  }));
  await openChanges(page, changesOf([madePlace("Use")], { entries }));
  const names = changeCounts(page).getByRole("listitem").filter({ hasText: "届く入口" }).getByRole("listitem");

  await expect(names).toHaveCount(firstEntries);
  await page.getByRole("button", { name: "ほか 295 件を出す" }).click();
  await expect(names).toHaveCount(manyEntries);
});

const zeros = [
  {
    name: "比べる先のブランチにいるとき",
    found: changesIn("analyzed", { branch: "main" }),
    title: "確かめるブランチと比べる先が、どちらも main です",
  },
  { name: "関数を変えていないとき", found: changesIn("analyzed"), title: "変更した関数は 0 件です" },
];

for (const { name, found, title } of zeros) {
  test(`NAV-06。${name}は、0 件の理由を文で出す`, async ({ page }) => {
    const asked = await openChanges(page, found);

    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
    await expect(changePlaces(page)).toHaveCount(0);
    expect(asked).toStrictEqual(["GET 3"]);
  });
}

test("NAV-06。影響する関数がなければ、一覧の場所に理由を出す", async ({ page }) => {
  await openChanges(page, changesOf([]));

  await expect(changeCounts(page)).toContainText("影響する関数0");
  await expect(changePlaces(page)).toContainText("呼んでいるほかの関数は、見つかりませんでした");
});

test("結果に入っていないものがあれば、数の上に知らせる", async ({ page }) => {
  const unread = ["a.go", "b.go", "c.go", "d.go"];
  await openChanges(page, {
    ...sampleChanges,
    uncommitted: true,
    unread,
    unreadable: ["shop-api/internal/broken"],
    missing: ["github.com/example/dep"],
  });

  await expect(page.getByRole("list", { name: "結果に入っていないもの" }).getByRole("listitem")).toHaveText([
    "まだコミットしていない変更は、結果に入っていません。",
    "解析に入っていない Go のファイルが 4 件あり、変更した関数を見落としているかもしれません（a.go、b.go、c.go ほか 1）。",
    "読めなかったパッケージが 1 件あり、影響を見落としているかもしれません（shop-api/internal/broken）。",
    "取得できなかった依存のパッケージが 1 件あり、影響を見落としているかもしれません（github.com/example/dep）。",
  ]);
});

for (const { colorScheme, width } of [
  { colorScheme: "light", width: 1440 },
  { colorScheme: "dark", width: 1440 },
  { colorScheme: "light", width: 800 },
] as const) {
  test(`${colorScheme}、幅 ${width} で、長い名前でも、文字が重ならず、はみ出さない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width, height: 1000 });
    const long =
      "PaymentConfirmationHandler.HandleConfirmationFromTheExternalProviderOfTheOldAndTheNewPaymentService.Again";
    const file =
      "internal/adapter/web/handlers/projects/analysis/internal/adapter/web/handlers/payment_confirmation.go";
    const entry = {
      method: "POST",
      path: "/organizations/{organizationId}/projects/{projectId}/payments/{paymentId}/confirmations/{confirmationId}",
      file,
      line: 3,
      before: true,
    };
    await openChanges(page, {
      ...changesOf(
        [
          madePlace(long, { calls: [{ file, line: 1234, name: long }], before: true }),
          madePlace("Handle", { file, calls: [{ file, line: 1234, name: long }], entries: [0] }),
          ...(sampleChanges.places ?? []),
        ],
        {
          entries: [entry],
          branch:
            "feature/confirm-payments-from-the-external-provider-of-the-old-and-the-new-payment-service-and-record-who-did-it",
          unread: [file],
          uncommitted: true,
        },
      ),
    });
    await expect(changeRows(page)).toHaveCount(sampleRows + longRows);

    // 欄からはみ出した文字は、切り取られて下の検査に出ない
    const hidden = await page.locator(".changes-scroll").evaluate((box) => box.scrollWidth - box.clientWidth);
    expect(hidden).toBe(0);
    const { compared, problems } = await textProblemsIn(page, ".changes");
    expect(compared).toBeGreaterThan(leastTexts);
    expect(problems).toStrictEqual([]);
  });
}
