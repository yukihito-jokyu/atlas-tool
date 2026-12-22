// 「注意するファイル」（#11）
import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import type { AnalysisResponse, HotspotItem, HotspotsResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";

const analyzed: AnalysisResponse = {
  state: "analyzed",
  stage: "",
  branch: "",
  started: "",
  reason: "",
  failed: "",
  previous: "",
  files: 21,
  functions: 31,
  calls: 38,
  percent: 0,
  remaining: 0,
};

// counts は「使っているファイルの数 変更回数 テスト」
function hotspot(path: string, counts: string, score: string): HotspotItem {
  const [users, changes, tests] = counts.split(" ");
  return { path, users: Number(users), changes: Number(changes), tested: tests === "あり", score };
}

const orderPath = "internal/model/order.go";
const pricePath = "internal/order/price.go";
const fillers = 44;
const fillerPath = (n: number) => `internal/gen/f${n}.go`;
const firstRows = 20;
const twoPages = 40;
// 2 ページ目の最初の行の、詰め物の番号
const firstOnPage2 = 15;
// 2 ページ目に出る、詰め物の番号
const onPage2 = 25;
const serverError = 500;

// testdata/sample に画面案の変更回数を渡したときの注意度（要件定義書の 5.10）と、半端な注意度の行と、注意度 0 の行
const sampleHotspots: HotspotItem[] = [
  hotspot(orderPath, "4 9 なし", "54"),
  hotspot(pricePath, "2 14 あり", "28"),
  hotspot("internal/order/service.go", "2 11 あり", "22"),
  hotspot("internal/handler/quote.go", "2 6 なし", "18"),
  hotspot("internal/order/quote.go", "1 8 なし", "12"),
  hotspot("internal/order/discount.go", "1 7 なし", "10.5"),
  ...Array.from({ length: fillers }, (_, i) => hotspot(fillerPath(i + 1), "0 0 なし", "0")),
];
const total = sampleHotspots.length;
const hash = "/#/hotspot?project=shop-api";

const sampleResponse: HotspotsResponse = { days: 90, hotspots: sampleHotspots };

async function answer(page: Page, found: HotspotsResponse | number = sampleResponse) {
  await page.route("/api/projects/shop-api/analysis", (route) => route.fulfill({ json: analyzed }));
  await page.route("/api/projects/shop-api/git", (route) => route.fulfill({ json: { problem: "" } }));
  const asked: string[] = [];
  await page.route("/api/projects/shop-api/hotspots", async (route) => {
    asked.push(route.request().url());
    await (typeof found === "number" ? route.fulfill({ status: found }) : route.fulfill({ json: found }));
  });
  const code = await answerCode(page, (file) => ({ status: 200, json: sampleCode(file) }));
  return { asked, code };
}

function rows(page: Page) {
  return page.getByRole("table").locator("tbody tr");
}

function row(page: Page, path: string) {
  return rows(page).filter({ has: page.getByRole("button", { name: path, exact: true }) });
}

function codeHead(page: Page) {
  return page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 });
}

test("HOT-07。行に、注意度とその計算を出す", async ({ page }) => {
  await answer(page);
  await page.goto(hash);

  await expect(page.getByRole("heading", { name: "注意するファイル", level: 1 })).toBeVisible();
  await expect(page.getByText("変更は、この 90 日のコミットで数えています。")).toBeVisible();

  const order = row(page, orderPath);
  await expect(order.getByRole("cell")).toHaveText([
    "1",
    `${orderPath}使っているファイル 4 × 変更 9回 × テストなし 1.5`,
    "なし",
    "54",
  ]);
  // テストのあるファイルには、1.5 倍を書かない
  await expect(row(page, pricePath).getByRole("cell")).toHaveText([
    "2",
    `${pricePath}使っているファイル 2 × 変更 14回`,
    "あり",
    "28",
  ]);
  // 1.5 倍で半端になる値は、丸めずに出す
  await expect(row(page, "internal/order/discount.go").getByRole("cell").last()).toHaveText("10.5");
});

test("HOT-06。上位 20 件を先に出し、「続きを見る」で 20 件ずつ足す", async ({ page }) => {
  await answer(page);
  await page.goto(hash);

  await expect(rows(page)).toHaveCount(firstRows);
  await expect(page.getByText(`${total}ファイル中 ${firstRows}件`)).toBeVisible();

  const more = page.getByRole("button", { name: "続きを見る" });
  await more.focus();
  await page.keyboard.press("Enter");

  await expect(rows(page)).toHaveCount(twoPages);
  await expect(page.getByText(`${total}ファイル中 ${twoPages}件`)).toBeVisible();
  // 足した最初の行へ移るので、続けて読める
  await expect(page.getByRole("button", { name: fillerPath(firstOnPage2), exact: true })).toBeFocused();

  await more.click();
  await expect(rows(page)).toHaveCount(total);
  await expect(page.getByText(`${total}ファイル中 ${total}件`)).toBeVisible();
  await expect(more).toHaveCount(0);
});

test("初めは注意度の最も高いファイルを選び、行を押すと、左にそのファイルのコードを出す", async ({ page }) => {
  const { asked, code } = await answer(page);
  await page.goto(hash);

  // 開いたときに選んだファイルは、履歴に積まない
  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(orderPath)}`);
  await expect(codeHead(page)).toHaveText("internal / model / order.go");
  await expect(row(page, orderPath)).toHaveAttribute("data-selected", "true");
  await expect(page.getByRole("button", { name: orderPath, exact: true })).toHaveAttribute("aria-current", "true");

  // ファイルの名前でなく、行の計算の所を押しても選ぶ
  await row(page, pricePath).getByText("使っているファイル 2 × 変更 14回").click();

  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(pricePath)}`);
  await expect(codeHead(page)).toHaveText("internal / order / price.go");
  await expect(row(page, pricePath)).toHaveAttribute("data-selected", "true");
  await expect(row(page, orderPath)).not.toHaveAttribute("data-selected");
  expect(code).toEqual([orderPath, pricePath]);
  // 選び直すたびに、履歴を読み直さない
  expect(asked).toHaveLength(1);

  await expect(page.getByRole("link", { name: "つながりで見る" })).toHaveAttribute(
    "href",
    `#/graph?project=shop-api&unit=file&file=${encodeURIComponent(pricePath)}`,
  );

  await page.goBack();
  await expect(codeHead(page)).toHaveText("internal / model / order.go");
});

test("キーボードだけで行を選べる", async ({ page }) => {
  await answer(page);
  await page.goto(hash);

  await page.getByRole("button", { name: orderPath, exact: true }).focus();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: pricePath, exact: true })).toBeFocused();
  await page.keyboard.press("Enter");

  await expect(codeHead(page)).toHaveText("internal / order / price.go");
});

test("「つながりで見る」で、そのファイルを選んだ「つながり」へ移る", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&file=${encodeURIComponent(pricePath)}`);

  await page.getByRole("link", { name: "つながりで見る" }).click();

  await expect(page).toHaveURL(`/#/graph?project=shop-api&unit=file&file=${encodeURIComponent(pricePath)}`);
});

test("NAV-03。上位 20 件の外のファイルを開き直すと、その行まで出して選ぶ", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&file=${encodeURIComponent(fillerPath(onPage2))}`);

  await expect(rows(page)).toHaveCount(twoPages);
  await expect(row(page, fillerPath(onPage2))).toHaveAttribute("data-selected", "true");
  await expect(codeHead(page)).toHaveText(`internal / gen / f${onPage2}.go`);
});

test("一度出した行は、上の行を選び直しても、履歴を行き来しても減らさない", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&file=${encodeURIComponent(fillerPath(onPage2))}`);
  await expect(rows(page)).toHaveCount(twoPages);

  await row(page, pricePath).getByRole("button").click();
  await expect(rows(page)).toHaveCount(twoPages);

  await page.goBack();
  const far = row(page, fillerPath(onPage2)).getByRole("button");
  await far.focus();
  await page.goForward();
  await expect(rows(page)).toHaveCount(twoPages);
  await expect(far).toBeFocused();
});

test("NAV-03。表にないファイルは、注意度の最も高いファイルに置き換える", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&file=missing.go`);

  await expect(page).toHaveURL(`${hash}&file=${encodeURIComponent(orderPath)}`);
  await expect(codeHead(page)).toHaveText("internal / model / order.go");
});

test("NAV-06。行にするファイルがなければ、ないことと理由を出す", async ({ page }) => {
  await answer(page, { days: 90, hotspots: [] });
  await page.goto(hash);

  await expect(page.getByRole("heading", { name: "注意するファイルはありません", level: 2 })).toBeVisible();
  await expect(page.getByText("解析の結果に、テスト以外の Go のファイルがありません。")).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
});

test("履歴を読めなければ、理由の場所を出し、もう一度読み込める", async ({ page }) => {
  const { asked } = await answer(page, serverError);
  await page.goto(hash);

  await expect(page.getByRole("heading", { name: "注意するファイルを読み込めませんでした", level: 2 })).toBeVisible();

  await page.unroute("/api/projects/shop-api/hotspots");
  await page.route("/api/projects/shop-api/hotspots", (route) => route.fulfill({ json: sampleResponse }));
  await page.getByRole("button", { name: "もう一度読み込む" }).click();

  await expect(rows(page)).toHaveCount(firstRows);
  expect(asked).toHaveLength(1);
});

test("履歴を読む間は、数えていることを出す", async ({ page }) => {
  await answer(page);
  await page.unroute("/api/projects/shop-api/hotspots");
  const held: Route[] = [];
  await page.route("/api/projects/shop-api/hotspots", (route) => {
    held.push(route);
  });
  await page.goto(hash);

  await expect(page.getByText("変更の回数を数えています")).toBeVisible();
  await held[0]?.fulfill({ json: sampleResponse });
  await expect(page.getByRole("status").filter({ hasText: `${total} ファイルの注意度を出しました` })).toBeAttached();
  await expect(rows(page)).toHaveCount(firstRows);
});
