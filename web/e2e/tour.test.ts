// 「読む順番」（#12、#105）。画面案 Fin-Tour
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { ReadFileRequest, TourResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";
import { code, hashParams, tree } from "./file-map-helpers";
import { answerPackages } from "./packages-server";
import { answer as answerRemove, menu, moreButton } from "./project-server";
import { answer } from "./switch-server";

const ok = 200;
const noContent = 204;
const unprocessable = 422;
const serverError = 500;
const hash = "/#/tour?project=shop-api";
const files = expected.tour;
// testdata/sample の読む順番（expected.json の tour）のうち、テストで移るファイル
const main = "cmd/api/main.go";
const order = "internal/handler/order.go";
const service = "internal/order/service.go";
const price = "internal/order/price.go";
const last = "internal/payment/client.go";
const sampleTour: TourResponse = { files };

type CodeAnswer = Parameters<typeof answerCode>[1];

// 読んだファイル（#105）を、atlas の保存先の代わりに、テストの中に覚える。ページを読み込み直しても残る。
// 送られたファイルを sent に記録する。failing が「読む」なら読めず、「送る」なら保存できない
async function answerRead(page: Page) {
  const store = { saved: [] as string[], sent: [] as string[], failing: "" as "" | "読む" | "送る" };
  await page.route("/api/projects/shop-api/tour/read", async (route) => {
    if (route.request().method() === "GET") {
      await (store.failing === "読む"
        ? route.fulfill({ status: serverError })
        : route.fulfill({ json: { files: store.saved } }));
      return;
    }
    const { file }: ReadFileRequest = route.request().postDataJSON();
    store.sent.push(file);
    if (store.failing === "送る") {
      await route.fulfill({ status: serverError });
      return;
    }
    if (!store.saved.includes(file)) {
      store.saved.push(file);
    }
    await route.fulfill({ status: noContent });
  });
  return store;
}

async function open(
  page: Page,
  found: TourResponse | number = sampleTour,
  more = "",
  codeAnswer: CodeAnswer = (file) => ({ status: ok, json: sampleCode(file) }),
) {
  await answer(page);
  await answerPackages(page);
  const read = await answerRead(page);
  const asked: string[] = [];
  await page.route("/api/projects/shop-api/tour", async (route) => {
    asked.push(route.request().url());
    await (typeof found === "number" ? route.fulfill({ status: found }) : route.fulfill({ json: found }));
  });
  const opened = await answerCode(page, codeAnswer);
  await page.goto(`${hash}${more}`);
  return { asked, opened, read };
}

function list(page: Page) {
  return page.getByRole("region", { name: "shop-api を読む順番" });
}

function row(page: Page, path: string) {
  return list(page)
    .getByRole("listitem")
    .filter({ has: page.getByText(path, { exact: true }) })
    .getByRole("button");
}

function count(page: Page) {
  return list(page).getByText(/ファイル · 読んだ/u);
}

function step(page: Page) {
  return page.locator(".tour-step-text");
}

// TUR-01、TUR-02、NAV-03
test("初めは 1 番目のファイルを開き、順番と読む理由を並べる", async ({ page }) => {
  const { asked } = await open(page);

  await expect(page.getByRole("heading", { name: "読む順番", level: 1 })).toBeVisible();
  await expect(list(page).getByRole("listitem")).toHaveCount(files.length);
  await expect(list(page).getByRole("button")).toHaveText(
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

test("一覧から外すと、そのプロジェクトの読んだ印も消える", async ({ page }) => {
  // 解析の状態は open の答えで上書きし、外すことだけを答えさせる
  const server = await answerRemove(page);
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  await page.evaluate(() => (location.hash = "#/projects"));
  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "一覧から外す" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(server.deletes).toStrictEqual(["shop-api"]);
  // atlas は外すときに、保存した読んだ記録を消す
  read.saved.length = 0;
  await page.evaluate(() => (location.hash = "#/tour?project=shop-api"));

  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
  await expect(row(page, main)).not.toHaveAttribute("data-read");
});

test("ほかのタブで外して足し直したプロジェクトは、開き直すと前の印を出さない", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  // ほかのタブで外して足し直すと、atlas の保存先から記録が消える
  read.saved.length = 0;
  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await page.goBack();

  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
  await expect(row(page, main)).not.toHaveAttribute("data-read");
});

test("保存できなければ、保存してある印に戻し、保存できなかったことを出す", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  read.failing = "送る";
  await page.getByRole("button", { name: "次へ" }).click();

  await expect(page.getByRole("alert")).toHaveText(
    "読んだ印を保存できなかったので、保存してある印に戻しました。もう一度そのファイルを開いてから移ってください。",
  );
  await expect(row(page, order)).not.toHaveAttribute("data-read");
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  // 次に保存できたら、知らせを消す
  read.failing = "";
  await page.getByRole("button", { name: "前へ" }).click();
  await expect(row(page, service)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 2 / ${files.length}`);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("読んだ印を読めなければ、数を出さず、読めなかったことを出して、送らない", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const read = await answerRead(page);
  read.failing = "読む";
  await page.route("/api/projects/shop-api/tour", (route) => route.fulfill({ json: sampleTour }));
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
  await page.goto(hash);

  await expect(page.getByRole("alert")).toHaveText(
    "読んだ印を読み込めませんでした。atlas が動いているかを確かめて、開き直してください。",
  );
  await expect(count(page)).toHaveCount(0);
  await expect(list(page).getByText(`${files.length}ファイル`, { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).not.toHaveAttribute("data-read");
  expect(read.sent).toStrictEqual([]);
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
  await open(page, { files: [] });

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
