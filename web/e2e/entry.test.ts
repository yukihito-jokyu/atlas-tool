import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { EntryResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";
import { answerEntry, sampleEntries, sampleEntry, sampleSteps } from "./entry-server";
import { code, hashParams, tree } from "./file-map-helpers";
import { functionHash } from "./function-map-helpers";
import { answerFunctionMap, functionOf, sampleFunctionMap } from "./function-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;
const create = "(*shop-api/internal/handler.OrderHandler).Create";
const calcTotal = "shop-api/internal/order.CalcTotal";
const health = "shop-api/internal/handler.Health";
// 開いた空のページと、入口の画面
const pages = 2;
const ordersAt = { at: "cmd/api/main.go:18", method: "POST", path: "/orders" };
const healthAt = { at: "cmd/api/main.go:20", method: "GET", path: "/health" };
const choiceOfHealth = { method: "GET", path: "/health", file: "cmd/api/main.go", line: "20" };

function entryHash(more: Record<string, string> = {}) {
  return `/#/entry?${new URLSearchParams({ project: "shop-api", ...more }).toString()}`;
}

async function open(page: Page, more: Record<string, string> = {}, answerWith?: () => EntryResponse) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
  const asked = await answerEntry(page, answerWith);
  await page.goto(entryHash(more));
  return asked;
}

function steps(page: Page) {
  return page.getByRole("tree", { name: "呼ばれる順" });
}

function row(page: Page, name: RegExp) {
  return steps(page).getByRole("treeitem", { name });
}

function chosen(fullName: string) {
  const { file, line } = functionOf(fullName);
  return { file, function: fullName, line: String(line) };
}

function made(change: Partial<EntryResponse>) {
  return () => ({ ...sampleEntry({ method: "", path: "", file: "", line: "" }), ...change });
}

// ENT-02〜ENT-05、NAV-03。画面案 Fin-Entry
test("入口を選ばずに開くと、最も広い入口の関数を呼ばれる順に並べ、受け付ける関数のコードを出す", async ({ page }) => {
  const asked = await open(page);

  await expect(page.getByRole("heading", { name: "入口から見る", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "入口 POST /orders" })).toBeVisible();
  await expect(page.getByText("入口 3", { exact: true })).toBeVisible();
  const want = sampleSteps("POST /orders");
  await expect(steps(page).getByRole("treeitem")).toHaveCount(want.length);
  await expect(page.getByText(`関数 ${want.length}`, { exact: true })).toBeVisible();
  // ENT-03。関数のコメントと、呼んでいる行
  await expect(row(page, /^3 /u)).toHaveAccessibleName(
    "3 OrderHandler.Create POST /orders を受け付ける。 cmd/api/main.go:18",
  );
  await expect(row(page, /^7 /u)).toHaveAccessibleName(
    "7 CalcTotal 明細の合計金額を返す(税込み)。 internal/order/service.go:23",
  );
  // ENT-02。深さは字下げで表し、支援技術には段で伝える
  await expect(row(page, /^8 /u)).toHaveAttribute("aria-level", "5");
  await expect(row(page, /^3 /u)).toHaveAttribute("aria-current", "true");
  await expect(code(page).getByRole("heading")).toHaveText("internal / handler / order.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", ...ordersAt, ...chosen(create) });
  await expect(page.getByText("この入口を通しで確かめるテストはありません。")).toBeVisible();
  // 選んだ入口を URL に入れても、読み直さない
  expect(asked).toHaveLength(1);

  // 開いたときに画面が決めた条件は、履歴に積まない
  expect(await page.evaluate(() => history.length)).toBe(pages);
});

// ENT-04
test("行を押すと、左にその関数のコードを出し、Enter でも選べる", async ({ page }) => {
  await open(page, ordersAt);

  await row(page, /^7 CalcTotal/u).click();

  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", ...ordersAt, ...chosen(calcTotal) });
  await expect(row(page, /^7 /u)).toHaveAttribute("aria-current", "true");
  const { startLine, endLine } = expected.functions.find(({ fullName }) => fullName === calcTotal) ?? {
    startLine: 0,
    endLine: 0,
  };
  await expect(code(page).locator(".code-line[data-selected]")).toHaveCount(endLine - startLine + 1);

  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");

  await expect(code(page).getByRole("heading")).toHaveText("internal / model / item.go");
  await expect(row(page, /^8 /u)).toHaveAttribute("aria-current", "true");

  await page.goBack();
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
});

test("左のコードで型の名前を押すと、その定義のファイルを出したままにする", async ({ page }) => {
  await open(page, ordersAt);
  await row(page, /^4 Service\.PlaceOrder/u).click();
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / service.go");

  await code(page).getByRole("link", { name: "Repository", exact: true }).click();

  await expect(code(page).getByRole("heading")).toHaveText("internal / order / repository.go");
  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    ...ordersAt,
    file: "internal/order/repository.go",
    line: "11",
  });
  await expect(steps(page).locator('[aria-current="true"]')).toHaveCount(0);
});

// 画面案 Fin-EntryHealth
test("関数を 1 つだけ使う入口も出す", async ({ page }) => {
  await open(page, healthAt);

  await expect(steps(page).getByRole("treeitem")).toHaveCount(1);
  await expect(row(page, /^1 /u)).toHaveAccessibleName("1 Health GET /health に答える。 cmd/api/main.go:20");
  await expect(page.getByText("関数 1", { exact: true })).toBeVisible();
  await expect(code(page).getByRole("heading")).toHaveText("internal / handler / health.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", ...healthAt, ...chosen(health) });
  await expect(page.getByText("この入口を通しで確かめるテストはありません。Middleware は通りません。")).toBeVisible();
});

// NAV-08、4.3
test("「つながりで見る」で、左のファイルを選んだ「つながり」へ移る", async ({ page }) => {
  await open(page, ordersAt);
  await row(page, /^7 CalcTotal/u).click();
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");

  await page.getByRole("link", { name: "つながりで見る" }).click();

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: "internal/order/price.go" });
  await expect(tree(page).locator('[aria-current="true"]')).toHaveAccessibleName(/^price\.go/u);
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
});

// ENT-01。画面案 Fin-EntryMenu
test("入口は、パスごとにまとめたメニューで、絞り込んで選ぶ", async ({ page }) => {
  await open(page, ordersAt);
  const button = page.getByRole("button", { name: "入口 POST /orders" });

  await button.click();

  const filter = page.getByRole("searchbox", { name: "入口を絞り込む" });
  await expect(filter).toBeFocused();
  const menu = page.getByRole("menu", { name: "入口を選ぶ" });
  await expect(menu.getByRole("menuitem")).toHaveText(
    sampleEntries.map(({ method, path, handler }) => `${method} ${path}${handler.name}`),
  );
  await expect(menu.getByText("/quotes", { exact: true })).toBeVisible();
  await expect(menu.getByRole("menuitem", { name: /POST \/orders/u })).toHaveAttribute("aria-current", "true");

  await filter.fill("quo");
  await expect(menu.getByRole("menuitem")).toHaveText(["GET /quotesQuoteHandler.Get"]);
  await filter.fill("nothing");
  await expect(page.getByText("当てはまる入口がありません")).toBeVisible();
  await filter.fill("QUO");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");

  await expect(page.getByRole("button", { name: "入口 GET /quotes" })).toBeFocused();
  await expect(steps(page).getByRole("treeitem")).toHaveCount(sampleSteps("GET /quotes").length);
  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    at: "cmd/api/main.go:19",
    method: "GET",
    path: "/quotes",
    ...chosen("(*shop-api/internal/handler.QuoteHandler).Get"),
  });
});

// ENT-05、3 章。1 つの入口に決まらないテストは、「ある」と言わない
for (const { name, change, text } of [
  {
    name: "確かめるテストがある",
    change: { tests: [{ fullName: "shop-api.TestOrders", name: "TestOrders", file: "a_test.go", line: 3 }] },
    text: "この入口を通しで確かめるテストがあります。TestOrders",
  },
  {
    name: "確かめるテストがあるか、わからない",
    change: { unsure: [{ fullName: "shop-api.TestAll", name: "TestAll", file: "a_test.go", line: 3 }] },
    text: "この入口を通しで確かめるテストがあるかは、わかりません。TestAll は、この入口かほかの入口を確かめています。",
  },
]) {
  test(`${name}ときは、そう出す`, async ({ page }) => {
    await open(page, {}, made(change));

    await expect(page.getByText(text)).toBeVisible();
  });
}

// ENT-06
test("同じ関数の 2 回目の行は、初めの番号を示し、→ でその行へ移る", async ({ page }) => {
  const [first, second] = sampleSteps("GET /health");
  if (first === undefined || second !== undefined) {
    throw new Error("GET /health has one step");
  }
  await open(
    page,
    {},
    made({ steps: [first, { ...first, number: 2, depth: 1, first: 1, callFile: "a.go", callLine: 9 }] }),
  );

  await expect(row(page, /^2 /u)).toHaveAccessibleName("2 Health GET /health に答える。 a.go:9 1 と同じ");
  await expect(page.getByText("関数 1", { exact: true })).toBeVisible();

  await row(page, /^2 /u).click();
  await page.keyboard.press("ArrowRight");

  await expect(row(page, /^1 /u)).toHaveAttribute("aria-selected", "true");
});

// NAV-06
for (const { name, change, title } of [
  { name: "入口がない", change: { entries: [], selected: -1, steps: [] }, title: "入口が見つかりません" },
  {
    name: "URL の入口が解析の結果にない",
    change: { selected: -1, steps: [] },
    title: "URL の入口が解析の結果にありません",
  },
  {
    name: "入口から呼ばれる関数がリポジトリにない",
    change: { steps: [] },
    title: "この入口から呼ばれる関数は、リポジトリの中に見つかりません",
  },
]) {
  test(`${name}ときは、理由を文で出す`, async ({ page }) => {
    await open(page, {}, made(change));

    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
    await expect(page.getByRole("region", { name: "コード" })).toHaveCount(0);
  });
}

// NAV-06、ANA-07、ANA-08。入口がないときは、解析が探す登録の書き方を出す
test("入口がないときは、対応している登録の書き方を出す", async ({ page }) => {
  await open(page, {}, made({ entries: [], selected: -1, steps: [] }));

  await expect(
    page.getByText("次の書き方の登録を探しましたが、読み取れる登録はありませんでした。", { exact: false }),
  ).toBeVisible();
  await expect(page.getByRole("definition")).toHaveText([
    "http.Handle、http.HandleFuncと、ServeMuxのHandle、HandleFunc",
    /^GET、POST、PUT、PATCH、DELETE、HEAD、OPTIONS、Any、Handle、Match、Static、StaticFile、NoRoute、NoMethod。Groupの接頭辞はパスにつなげます$/u,
  ]);
  await expect(page.getByRole("term")).toHaveText(["net/http", "Gin"]);
  await expect(page.getByRole("button", { name: /^入口 /u })).toHaveCount(0);
});

// NAV-03。「ファイル:行」の形でない at は、ほかの入口に置き換えない
for (const at of ["deleted", ":18", ":"]) {
  test(`URL の登録の場所が ${at} なら、解析の結果にないと出し、URL を書き換えない`, async ({ page }) => {
    await open(page, { ...healthAt, at });

    await expect(page.getByRole("heading", { name: "URL の入口が解析の結果にありません", level: 2 })).toBeVisible();
    expect(hashParams(page)).toStrictEqual({ project: "shop-api", ...healthAt, at });
  });
}

// ENT-01。パスを見出しにしてまとめ、パスを読み取れない入口は最後にまとめる
test("入口は、パスの見出しの下にまとまり、パスを読み取れない入口は最後に出る", async ({ page }) => {
  const [first, ...rest] = sampleEntries;
  if (first === undefined) {
    throw new Error("sample has entries");
  }
  const unknown = { ...first, method: "", path: "", file: "cmd/api/main.go", line: 30 };
  const entries = [first, { ...first, method: "POST" }, ...rest, unknown];
  await open(page, healthAt, () => ({ ...sampleEntry(choiceOfHealth), entries }));

  await page.getByRole("button", { name: "入口 GET /health" }).click();

  const menu = page.getByRole("menu", { name: "入口を選ぶ" });
  const groups = menu.locator(":scope > div");
  const titles = [...new Set(sampleEntries.map(({ path }) => path)), "パスを読み取れない入口"];
  await expect(groups.locator(":scope > [aria-hidden=true]")).toHaveText(titles);
  await expect(groups.nth(0).getByRole("menuitem")).toHaveText([
    `GET ${first.path}${first.handler.name}`,
    `POST ${first.path}${first.handler.name}`,
  ]);
  await expect(groups.last().getByRole("menuitem")).toHaveAccessibleName(`cmd/api/main.go:30 ${first.handler.name}`);
});

// ENT-01。同じメソッドとパスを別の場所で登録していれば、登録の場所で見分ける
test("同じパスの登録がいくつもあれば、メニューに登録の場所を添える", async ({ page }) => {
  const at = sampleEntries.findIndex(({ path }) => path === "/health");
  const registered = sampleEntries[at];
  if (registered === undefined) {
    throw new Error("sample has GET /health");
  }
  const entries = sampleEntries.toSpliced(at + 1, 0, { ...registered, file: "internal/x.go", line: 5 });
  await open(page, healthAt, () => ({ ...sampleEntry(choiceOfHealth), entries, selected: at }));

  await page.getByRole("button", { name: "入口 GET /health" }).click();

  const menu = page.getByRole("menu", { name: "入口を選ぶ" });
  const items = menu.getByRole("menuitem", { name: /^GET \/health/u });
  await expect(items.nth(0)).toHaveAccessibleName("GET /health Health cmd/api/main.go:20");
  await expect(items.nth(1)).toHaveAccessibleName("GET /health Health internal/x.go:5");
  await expect(menu.getByRole("menuitem", { name: /POST \/orders/u })).toHaveAccessibleName(
    "POST /orders OrderHandler.Create",
  );
});

// ENT-05。呼ばれる関数がリポジトリになくても、テストの有無は出す
test("呼ばれる関数がリポジトリにない入口でも、確かめるテストと Middleware を出す", async ({ page }) => {
  await open(page, healthAt, () => ({
    ...sampleEntry(choiceOfHealth),
    steps: [],
    tests: [{ fullName: "shop-api.TestMissing", name: "TestMissing", file: "a_test.go", line: 9 }],
  }));

  await expect(
    page.getByRole("heading", { name: "この入口から呼ばれる関数は、リポジトリの中に見つかりません", level: 2 }),
  ).toBeVisible();
  await expect(
    page.getByText("この入口を通しで確かめるテストがあります。TestMissing Middleware は通りません。"),
  ).toBeVisible();
});

// 4.3、FUN-04。届く入口の名前から「入口から見る」へ移る
test("つながりの届く入口の名前を押すと、その入口を「入口から見る」で開く", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
  await answerFunctionMap(page, ({ file, fullName, depth }) => ({
    json: sampleFunctionMap(file, fullName, depth || "3"),
  }));
  await answerEntry(page);
  await page.goto(functionHash(chosen(calcTotal)));

  await page.getByRole("region", { name: "届く入口" }).getByRole("link", { name: "GET /quotes" }).click();

  await expect(page.getByRole("button", { name: "入口 GET /quotes" })).toBeVisible();
  await expect(row(page, /^3 QuoteHandler\.Get/u)).toHaveAttribute("aria-current", "true");
});
