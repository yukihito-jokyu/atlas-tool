// 「読む順番」（#12、#105）。画面案 Fin-Tour
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { sampleCode } from "./code-server";
import { code, hashParams, tree } from "./file-map-helpers";
import {
  count,
  files,
  hash,
  last,
  list,
  main,
  ok,
  open,
  order,
  price,
  row,
  sampleTour,
  serverError,
  service,
} from "./tour-helpers";

const unprocessable = 422;

function step(page: Page) {
  return page.locator(".tour-step-text");
}

// TUR-01、TUR-02、NAV-03
test("初めは 1 番目のファイルを開き、順番と読む理由を並べる", async ({ page }) => {
  const { asked } = await open(page);

  await expect(page.getByRole("heading", { name: "読む順番", level: 1 })).toBeVisible();
  await expect(list(page).getByRole("listitem")).toHaveCount(files.length);
  await expect(list(page).getByRole("listitem").getByRole("button")).toHaveText(
    files.map(({ path, reason }, i) => `${i + 1}${path}${reason}`),
  );
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);

  // 開いたときに画面が決めたファイルは、履歴に積まない
  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(main)}`);
  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(code(page).getByRole("heading")).toHaveText("cmd / api / main.go");
  await expect(step(page)).toHaveText(`1 / ${files.length} · 入口を3つ登録しています`);
  expect(asked).toHaveLength(1);
});

// TUR-04
test("「前へ」「次へ」で移り、移る前に開いていたファイルに読んだ印を付けて数える", async ({ page }) => {
  await open(page);
  const next = page.getByRole("button", { name: "次へ" });
  const previous = page.getByRole("button", { name: "前へ" });
  await expect(previous).toHaveAttribute("aria-disabled", "true");

  await next.click();

  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(order)}`);
  await expect(code(page).getByRole("heading")).toHaveText("internal / handler / order.go");
  await expect(step(page)).toHaveText(`2 / ${files.length} · Create は POST /orders を受け付ける。`);
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(row(page, main)).toContainText("読んだ");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  // ボタンはコードを読む間も消えないので、続けてキーボードで進める
  await next.focus();
  await page.keyboard.press("Enter");
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / service.go");
  await expect(next).toBeFocused();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 2 / ${files.length}`);

  // 戻っても、読んだ印は外さず、数も減らさない
  await previous.click();
  await expect(code(page).getByRole("heading")).toHaveText("internal / handler / order.go");
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, service)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 3 / ${files.length}`);

  // 「戻る」でも移れる
  await page.goBack();
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / service.go");
});

test("行を押すとそのファイルへ移り、最後のファイルでは「次へ」を押せない", async ({ page }) => {
  const { opened } = await open(page);

  await row(page, price).click();

  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(price)}`);
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  await expect(step(page)).toHaveText(`4 / ${files.length} · CalcTotal は明細の合計金額を返す(税込み)。`);
  // 飛ばしたファイルは開いていないので、読んだとしない
  await expect(row(page, order)).not.toHaveAttribute("data-read");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  await row(page, last).click();
  await expect(row(page, last)).toHaveAttribute("aria-current", "step");
  const next = page.getByRole("button", { name: "次へ" });
  await expect(next).toHaveAttribute("aria-disabled", "true");
  // 押せないことは支援技術に伝え、ボタンは残してフォーカスを失わせない
  await next.press("Enter");
  await expect(next).toBeFocused();
  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(last)}`);
  expect(opened).toEqual([main, price, last]);
});

test("読んだ印は、ほかの画面へ移って戻っても残る", async ({ page }) => {
  await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await page.goBack();

  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
});

test("コードを出せなかったファイルは、移っても読んだとしない", async ({ page }) => {
  await open(page, sampleTour, "", (file) =>
    file === main ? { status: unprocessable, json: { problem: "unreadable" } } : { status: ok, json: sampleCode(file) },
  );
  await expect(page.getByRole("heading", { name: "ファイルを読めませんでした", level: 2 })).toBeVisible();

  await page.getByRole("button", { name: "次へ" }).click();

  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).not.toHaveAttribute("data-read");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
});

test("TUR-06。読んだ印は保存先に送り、ページを読み込み直しても残る", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 2 / ${files.length}`);
  // 戻って移り直しても、送るのは 1 回だけにする
  await page.getByRole("button", { name: "前へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 3 / ${files.length}`);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, service)).toHaveAttribute("aria-current", "step");
  await expect.poll(() => read.sent).toStrictEqual([main, order, service]);

  await page.reload();

  await expect(row(page, service)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(row(page, order)).toHaveAttribute("data-read", "true");
  await expect(row(page, price)).not.toHaveAttribute("data-read");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 3 / ${files.length}`);
});

test("解析し直して順番から外れたファイルは、保存してあっても数えない", async ({ page }) => {
  const { read } = await open(page);
  read.saved.push("internal/gone.go", main);
  await page.reload();

  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
});

// NAV-08
test("「つながりで見る」で、開いているファイルを選んだ「つながり」へ移る", async ({ page }) => {
  await open(page, sampleTour, `&file=${encodeURIComponent(price)}`);
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");

  await page.getByRole("link", { name: "つながりで見る" }).click();

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: price });
  await expect(tree(page).locator('[aria-current="true"]')).toHaveAccessibleName(/^price\.go/u);
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
});

test("NAV-03。順番にないファイルは、1 番目のファイルに置き換える", async ({ page }) => {
  await open(page, sampleTour, "&file=missing.go");

  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(main)}`);
  await expect(code(page).getByRole("heading")).toHaveText("cmd / api / main.go");
});

test("NAV-06。並べるファイルがなければ、ないことと理由を出す", async ({ page }) => {
  await open(page, { files: [], original: [] });

  await expect(page.getByRole("heading", { name: "読む順番に並べるファイルはありません", level: 2 })).toBeVisible();
  await expect(page.getByText("解析の結果に、テスト以外の Go のファイルがありません。")).toBeVisible();
  await expect(page.getByRole("button", { name: "次へ" })).toHaveCount(0);
});

test("読み込めなければ、もう一度読み込める", async ({ page }) => {
  const { asked } = await open(page, serverError);

  await expect(page.getByRole("heading", { name: "読む順番を読み込めませんでした", level: 2 })).toBeVisible();

  await page.unroute("/api/projects/shop-api/tour");
  await page.route("/api/projects/shop-api/tour", (route) => route.fulfill({ json: sampleTour }));
  await page.getByRole("button", { name: "もう一度読み込む" }).click();

  await expect(list(page).getByRole("listitem")).toHaveCount(files.length);
  expect(asked).toHaveLength(1);
});
