import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import { answerAll } from "./function-map-helpers";
import { serverError } from "./project-server";
import { answerNames, candidates, madeNames, options, searchBox } from "./search-helpers";
import { switchButton, switchMenu } from "./switch-server";

const graph = "/#/graph?project=shop-api";
const many = 3000;
const notFound = 404;
const conflict = 409;
const both = 2;
const shownInAll = 10;

function message(page: Page) {
  return page.getByRole("banner").locator(".search").getByRole("status");
}

test("1 件もなければ、ないことと、探した範囲を文で出す", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);

  await searchBox(page).fill("nope");

  await expect(message(page)).toHaveText(
    "「nope」を含む関数とファイルの名前も、コードの行もありません。解析した Go のファイルの、名前と今の中身から探しました。文字を減らすか、つづりを確かめてください。",
  );
  await expect(message(page)).toBeInViewport();
  await expect(candidates(page)).toHaveCount(0);
  await page.keyboard.press("Enter");
  await expect(searchBox(page)).toHaveValue("nope");
});

test("プロジェクトのない画面では、選ぶよう文で出し、何も読まない", async ({ page }) => {
  const asked = await answerNames(page);
  await page.goto("/#/graph");

  await searchBox(page).fill("calc");

  await expect(message(page)).toHaveText("プロジェクトを選ぶと、その中のファイル、関数、コードを探せます。");
  expect(asked).toStrictEqual([]);
});

for (const status of [notFound, conflict]) {
  test(`使える解析の結果がなければ（${status}）、解析してから探すよう文で出し、後で読めれば候補を出す`, async ({
    page,
  }) => {
    await answerAll(page);
    await page.route("/api/projects/*/names", (route) => route.fulfill({ status, json: { problem: "notAnalyzed" } }));
    await page.goto("/#/project-settings?project=shop-api");

    await searchBox(page).fill("calc");
    await expect(message(page)).toHaveText(
      "このプロジェクトには、使える解析の結果がありません。解析が終わると探せます。",
    );

    await answerNames(page);
    await searchBox(page).press("T");
    await expect(options(page)).toHaveCount(both);
  });
}

test("読めなければ理由を出し、文字を入れ直すと読み直す", async ({ page }) => {
  await answerAll(page);
  await page.route("/api/projects/*/names", (route) => route.fulfill({ status: serverError }));
  await page.goto(graph);

  await searchBox(page).fill("calc");
  await expect(message(page)).toHaveText(
    "探す名前を読み込めませんでした。atlas が動いているかを確かめて、文字を入れ直してください。",
  );

  await answerNames(page);
  await searchBox(page).press("T");
  await expect(options(page)).toHaveCount(both);
});

test("プロジェクトを切り替えると、前の文字と候補が消え、前のプロジェクトの遅い答えも出ない", async ({ page }) => {
  await answerAll(page);
  const held: Route[] = [];
  await page.route("/api/projects/shop-api/names", (route) => {
    held.push(route);
  });
  await page.route("/api/projects/market-api/names", (route) =>
    route.fulfill({ json: madeNames(["m.go:1 MarketSave"]) }),
  );
  await page.goto(graph);
  await searchBox(page).fill("save");
  await expect.poll(() => held.length).toBeGreaterThan(0);

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await expect(searchBox(page)).toHaveValue("");
  await searchBox(page).fill("save");
  await expect(options(page)).toHaveText(["MarketSavem.go:1"]);

  await Promise.all(held.map((route) => route.fulfill({ json: madeNames(["s.go:1 ShopSave", "s.go:2 ShopSaveAll"]) })));
  // 遅い答えを使うなら、描き直した後に出る
  await page.evaluate(async () => {
    await new Promise((resolve) => {
      requestAnimationFrame(() => requestAnimationFrame(resolve));
    });
  });
  await expect(options(page)).toHaveText(["MarketSavem.go:1"]);
});

test("次のプロジェクトの名前を読んでいる間に、前のプロジェクトの候補を出さない", async ({ page }) => {
  await answerNames(page, madeNames(["s.go:1 ShopSave"]));
  const held: Route[] = [];
  await page.route("/api/projects/market-api/names", (route) => {
    held.push(route);
  });
  await page.goto(graph);
  await searchBox(page).fill("save");
  await expect(options(page)).toHaveText(["ShopSaves.go:1"]);

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await expect(searchBox(page)).toHaveValue("");
  await searchBox(page).fill("save");

  await expect(message(page)).toHaveText("探す名前を読み込んでいます。");
  await expect(candidates(page)).toHaveCount(0);
  await Promise.all(held.map((route) => route.fulfill({ json: madeNames(["m.go:1 MarketSave"]) })));
  await expect(options(page)).toHaveText(["MarketSavem.go:1"]);
});

test("前のプロジェクトの名前を読めなくても、次に引き継がず、検索欄に入ってから 1 度だけ読む", async ({ page }) => {
  await answerAll(page);
  await page.route("/api/projects/shop-api/names", (route) => route.fulfill({ status: serverError }));
  const held: Route[] = [];
  await page.route("/api/projects/market-api/names", (route) => {
    held.push(route);
  });
  await page.goto(graph);
  await searchBox(page).fill("save");
  await expect(message(page)).toContainText("読み込めませんでした");

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await expect(switchButton(page)).toContainText("market-api");
  await expect(searchBox(page)).toHaveValue("");
  // 切り替えただけで読むなら、描き直した後に届く
  await page.evaluate(async () => {
    await new Promise((resolve) => {
      requestAnimationFrame(() => requestAnimationFrame(resolve));
    });
  });
  expect(held).toHaveLength(0);

  await searchBox(page).pressSequentially("save");
  await expect(message(page)).toHaveText("探す名前を読み込んでいます。");
  expect(held).toHaveLength(1);
});

test("解析し直した後に検索欄へ戻ると、新しい名前から探す", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 OldName"]));
  await page.goto(graph);
  await searchBox(page).fill("name");
  await expect(options(page)).toHaveText(["OldNamea.go:1"]);
  await searchBox(page).blur();

  await answerNames(page, madeNames(["a.go:1 NewName"]));
  await searchBox(page).click();

  await expect(options(page)).toHaveText(["NewNamea.go:1"]);
});

test("数千の名前でも、打つ間は読み直さず、種類ごとに 5 件だけ描く", async ({ page }) => {
  const numbers = Array.from({ length: many }, (_, i) => i);
  const asked = await answerNames(
    page,
    madeNames(
      numbers.map((n) => `p${n}/service.go:${n} HandleService`),
      numbers.map((n) => `p${n}/service.go`),
    ),
  );
  await page.goto(graph);
  await searchBox(page).focus();
  // 開発のときの二重の描画と違い、ビルドした画面では 1 回だけ読む
  await expect.poll(() => asked.length).toBe(1);

  await searchBox(page).pressSequentially("service");

  await expect(candidates(page).getByRole("group")).toHaveCount(both);
  await expect(options(page)).toHaveCount(shownInAll);
  await expect(message(page)).toHaveText(`関数 ${many.toLocaleString()} 件、ファイル ${many.toLocaleString()} 件`);
  expect(asked).toHaveLength(1);
});
