import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { CodeResponse } from "../src/api-types";
import { answerCode, sampleCode, servicePath } from "./code-server";
import { calcTotal } from "./function-server";
import { chosen, functionHash } from "./function-map-helpers";
import { fileBox, fileHash, pricePath } from "./file-map-helpers";
import { activeOption, answerNames, answerSearch, madeHits, options, placeOf, searchBox } from "./search-helpers";

const ok = 200;
const totalLine = 23;
// 送ったことがわかるよう、欄に収まらない長さにする
const lineHeight = 22;
const longLines = 400;
const farLine = 300;
const middleLine = 150;
const nearLine = 10;

function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

function line(page: Page, n: number) {
  return code(page).locator(`[data-line="${n}"]`);
}

// 選んだ行だけに、印を付ける
async function expectPointed(page: Page, n: number) {
  await expect(line(page, n)).toBeInViewport();
  await expect(code(page).locator("[aria-current]")).toHaveCount(1);
  await expect(line(page, n)).toHaveAttribute("aria-current", "location");
  await expect(code(page).locator("[data-selected]")).toHaveCount(0);
}

async function answerHit(page: Page, n: number) {
  await answerSearch(page, (route) =>
    route.fulfill({ json: madeHits([`${servicePath}:${n} o.Total = CalcTotal(o.Items)`]) }),
  );
}

async function pick(page: Page, text = "o.total = ") {
  await searchBox(page).fill(text);
  await expect(activeOption(page)).toContainText("o.Total");
  await page.keyboard.press("Enter");
}

function longCode(): CodeResponse {
  return {
    lines: Array.from({ length: longLines }, (_, i) => [{ text: `// ${i + 1}`, kind: "comment" }]),
    functions: [],
    types: 0,
    changed: false,
    definitions: [],
    uses: [],
  };
}

async function answerLong(page: Page) {
  await answerNames(page);
  await answerCode(page, (file) => ({ status: ok, json: file === servicePath ? longCode() : sampleCode(file) }));
}

async function scrollTo(page: Page, n: number) {
  await code(page)
    .locator(".code-body")
    .evaluate((body, top) => body.scrollTo({ top }), (n - 1) * lineHeight);
  await expect(line(page, n)).toBeInViewport();
}

test("選ぶと、ファイルの単位でその行を見せて印を付け、前の関数と開いた列を引き継がない。戻ると元に戻る", async ({
  page,
}) => {
  await answerNames(page);
  await answerHit(page, totalLine);
  const before = { depth: "1", tests: "hide", ...chosen(calcTotal), open: "left1-20" };
  await page.goto(functionHash(before));
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("CalcTotal");

  await pick(page);

  await expect
    .poll(() => placeOf(page))
    .toStrictEqual({
      screen: "#/graph",
      project: "shop-api",
      unit: "file",
      file: servicePath,
      line: String(totalLine),
      depth: "1",
      tests: "hide",
    });
  await expectPointed(page, totalLine);
  await expect(line(page, totalLine)).toContainText("o.Total = CalcTotal(o.Items)");
  await expect(searchBox(page)).toHaveValue("");

  await page.goBack();
  await expect
    .poll(() => placeOf(page))
    .toStrictEqual({ screen: "#/graph", project: "shop-api", unit: "function", ...before });
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("CalcTotal");
});

test("ほかの画面から行を押すと「つながり」で開き、戻ると元の画面に戻る", async ({ page }) => {
  await answerNames(page);
  await answerHit(page, totalLine);
  await page.goto("/#/diff?project=shop-api");

  await searchBox(page).fill("o.total");
  await options(page).first().click();

  await expectPointed(page, totalLine);
  await page.goBack();
  await expect.poll(() => placeOf(page)).toStrictEqual({ screen: "#/diff", project: "shop-api" });
});

test("同じ行を選び直すと、ほかの所を読んでいても、その行へ送り直す", async ({ page }) => {
  await answerLong(page);
  await answerHit(page, farLine);
  await page.goto(fileHash(servicePath));
  await pick(page);
  await expectPointed(page, farLine);
  await scrollTo(page, 1);
  await expect(line(page, farLine)).toHaveCount(0);

  await pick(page);

  await expectPointed(page, farLine);

  // ほかのファイルを見て戻ったときも、送り直す前に読んでいた所でなく、この行を見せる
  await fileBox(page, pricePath).click();
  await expect(code(page).getByRole("heading")).toContainText("price.go");
  await page.goBack();
  await expectPointed(page, farLine);
});

test("選んでいる関数の始まる行を選んでも、戻ると、読んでいた所に戻る", async ({ page }) => {
  await answerNames(page);
  const fn = { fullName: "shop-api/internal/order.Long", startLine: nearLine, endLine: longLines };
  await answerCode(page, () => ({ status: ok, json: { ...longCode(), functions: [fn] } }));
  await answerHit(page, nearLine);
  await page.goto(fileHash(servicePath, { function: fn.fullName, line: String(nearLine) }));
  await expect(line(page, nearLine)).toBeInViewport();
  await scrollTo(page, middleLine);

  await pick(page);
  await expectPointed(page, nearLine);

  await page.goBack();
  await expect(line(page, middleLine)).toBeInViewport();
  await expect(line(page, nearLine)).toHaveCount(0);
});

test("同じファイルの別の行へ移って戻ると、読んでいた所に戻る", async ({ page }) => {
  await answerLong(page);
  await answerHit(page, farLine);
  await page.goto(fileHash(servicePath));
  await expect(line(page, 1)).toBeInViewport();
  await scrollTo(page, middleLine);

  await pick(page);
  await expectPointed(page, farLine);

  await page.goBack();
  await expect(line(page, middleLine)).toBeInViewport();
  await expect(line(page, farLine)).toHaveCount(0);
  await expect(code(page).locator("[aria-current]")).toHaveCount(0);
});

for (const isSame of [false, true]) {
  test(`コードの欄を閉じていても、開いてその行を見せる（${isSame ? "同じ" : "別の"}行）`, async ({ page }) => {
    await answerLong(page);
    await answerHit(page, farLine);
    await page.goto(fileHash(servicePath, isSame ? { line: String(farLine) } : {}));
    await expect(line(page, isSame ? farLine : 1)).toBeInViewport();
    await scrollTo(page, middleLine);
    await page.getByRole("button", { name: "コードを閉じる" }).click();
    await expect(code(page)).toBeHidden();

    await pick(page);

    await expectPointed(page, farLine);
    await expect(page.getByRole("button", { name: "コードを閉じる" })).toBeVisible();
  });
}

test("コードの欄を閉じたまま開いた画面から行を選んで戻ると、URL の指す行を見せる", async ({ page }) => {
  await answerLong(page);
  await answerHit(page, farLine);
  await page.goto(fileHash(servicePath, { line: String(middleLine) }));
  await page.getByRole("button", { name: "コードを閉じる" }).click();
  await page.reload();
  // 閉じた欄は役割で探せない
  await expect(page.locator('[data-line="1"]')).toBeAttached();

  await pick(page);
  await expectPointed(page, farLine);

  await page.goBack();
  await expectPointed(page, middleLine);
});

test("コードの欄を閉じて戻った後に、URL の指す行を選び直すと、前に読んでいた所でなく、その行を見せる", async ({
  page,
}) => {
  await answerLong(page);
  await answerHit(page, nearLine);
  await page.goto(fileHash(servicePath, { line: String(farLine) }));
  await expect(line(page, farLine)).toBeInViewport();
  await scrollTo(page, middleLine);
  await pick(page);
  await expectPointed(page, nearLine);
  await page.getByRole("button", { name: "コードを閉じる" }).click();
  await page.goBack();
  await expect.poll(() => placeOf(page)).toMatchObject({ line: String(farLine) });

  await answerHit(page, farLine);
  await pick(page);

  await expectPointed(page, farLine);
});

test("名前の候補を選んだときは、閉じたコードの欄を開かない", async ({ page }) => {
  await answerLong(page);
  await page.goto(fileHash(servicePath));
  await page.getByRole("button", { name: "コードを閉じる" }).click();

  await searchBox(page).fill("price.go");
  await expect(activeOption(page)).toContainText("price.go");
  await page.keyboard.press("Enter");

  await expect.poll(() => placeOf(page)).toMatchObject({ file: "internal/order/price.go" });
  await expect(page.getByRole("button", { name: "コードを開く" })).toBeVisible();
});
