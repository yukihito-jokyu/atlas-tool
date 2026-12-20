// 関数の単位で、どの関数を選ぶか（MAP-02、MAP-11、MAP-14）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { serverError } from "./project-server";
import { answerCode, sampleCode, tokensOf } from "./code-server";
import { button, code, hashParams, tree } from "./file-map-helpers";
import { answerAll, chosen, counts, functionHash, unitButton } from "./function-map-helpers";
import { answerFunctionMap, calcTotal, placeOrder, sampleFunctionMap } from "./function-server";

const ok = 200;
const conflict = 409;
const typesOnly = "internal/order/repository.go";
const pricePath = "internal/order/price.go";
const inFunctions = { project: "shop-api", unit: "function" };

async function expectSelected(page: Page, fullName: string) {
  await expect.poll(() => hashParams(page)).toStrictEqual({ ...inFunctions, ...chosen(fullName) });
  await expect(page.locator('.map-box[aria-pressed="true"]')).toHaveCount(1);
  await expect(page.locator('.map-box[aria-pressed="true"]')).toHaveAttribute("data-path", / /u);
}

async function record(page: Page) {
  return await answerFunctionMap(page, ({ file, fullName }) => ({ json: sampleFunctionMap(file, fullName) }));
}

test("MAP-14。初めて関数の単位を開くと、最も多くの関数から呼ばれている関数を、履歴を積まずに、1 回の読み込みで選ぶ", async ({
  page,
}) => {
  await answerAll(page);
  const asked = await record(page);
  await page.goto("/#/graph?project=shop-api");

  await unitButton(page, "関数").click();

  await expectSelected(page, expected.firstFunction);
  await expect(code(page)).toBeVisible();
  expect(asked).toStrictEqual([{ file: "", fullName: "", line: "", depth: "3" }]);

  await page.goBack();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });
});

test("MAP-14。前に選んでいた関数を、開き直したときに出す。無くなっていれば使わない", async ({ page }) => {
  await answerAll(page);
  await page.goto(functionHash(chosen(placeOrder)));
  await expectSelected(page, placeOrder);

  await page.goto("/#/graph?project=shop-api");
  await unitButton(page, "関数").click();
  await expectSelected(page, placeOrder);

  await answerFunctionMap(page, ({ file, fullName }) => ({
    json: sampleFunctionMap(file, fullName === placeOrder ? "gone" : fullName),
  }));
  await page.goto("/#/graph?project=shop-api");
  await unitButton(page, "関数").click();
  await expectSelected(page, expected.firstFunction);
});

test("MAP-01。ファイルの単位で選んでいた関数を引き継ぎ、ファイルだけなら、そのファイルの関数を選ぶ", async ({
  page,
}) => {
  await answerAll(page);
  const asked = await record(page);
  await page.goto(functionHash({ unit: "file", ...chosen(placeOrder) }));
  await unitButton(page, "関数").click();
  await expectSelected(page, placeOrder);

  await unitButton(page, "ファイル").click();
  await expect.poll(() => hashParams(page)).toStrictEqual({ ...inFunctions, unit: "file", ...chosen(placeOrder) });

  await page.goto(functionHash({ unit: "file", file: pricePath }));
  await unitButton(page, "関数").click();
  await expectSelected(page, calcTotal);
  expect(asked.at(-1)).toStrictEqual({ file: pricePath, fullName: "", line: "", depth: "3" });
});

test("MAP-02。一覧のファイルを押すと、関数の単位のまま、そのファイルの関数を選ぶ。関数がなければ文で出す", async ({
  page,
}) => {
  await answerAll(page);
  await answerFunctionMap(page, ({ file, fullName }) => ({
    json: file === typesOnly ? sampleFunctionMap("none", "") : sampleFunctionMap(file, fullName),
  }));
  await page.goto(functionHash(chosen(placeOrder)));
  await expect(tree(page)).toContainText("ファイルを押すと、その中の関数を選びます。");

  await tree(page)
    .getByRole("treeitem", { name: /^price\.go /u })
    .click();
  await expectSelected(page, calcTotal);

  await tree(page)
    .getByRole("treeitem", { name: /^repository\.go /u })
    .click();
  await expect(page.getByRole("heading", { name: "このファイルには関数がありません", level: 2 })).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ ...inFunctions, file: typesOnly });
  await expect(counts(page)).toHaveCount(0);
});

test("MAP-11。コードの名前を押すと、関数は関数の単位のまま選び、型はファイルの単位で開く", async ({ page }) => {
  await answerAll(page);
  await page.goto(functionHash(chosen(placeOrder)));

  // 宣言の名前にも付ける。ほかの関数とつながらない関数を選ぶ手段になる
  await expect(code(page).locator('[data-line="18"]').getByRole("link")).toHaveText([
    "Service",
    "PlaceOrder",
    "Input",
    "Order",
  ]);
  await code(page).getByRole("link", { name: "CalcTotal" }).click();
  await expectSelected(page, calcTotal);

  await page.goBack();
  await code(page).getByRole("link", { name: "Repository" }).click();
  const repository = expected.types.find(({ name }) => name === "Repository");
  await expect
    .poll(() => hashParams(page))
    .toStrictEqual({ ...inFunctions, unit: "file", file: typesOnly, line: String(repository?.line) });
});

test("MAP-11。宣言の名前を押すと、同じファイルの別の関数を選ぶ", async ({ page }) => {
  const broken = ["", "func (", "\tl *List[K, V],", ") Put(k K) {", "}"];
  const lines = ["package order", "", "func (l *List[K, V]) Get(k K) V {", "}", "", "func init() { Get() }", ...broken];
  const functions = [
    { fullName: "(*m/order.List[K, V]).Get", startLine: 3, endLine: 4 },
    { fullName: "m/order.init", startLine: 6, endLine: 6 },
    { fullName: "(*m/order.List[K, V]).Put", startLine: 8, endLine: 11 },
    // 解析の後に書き換えられて、行が合わない
    { fullName: "m/order.Gone", startLine: 4, endLine: 4 },
  ];
  await answerAll(page);
  await answerCode(page, (file) => ({
    status: ok,
    json: { ...sampleCode(file), lines: lines.map((line) => tokensOf(line)), functions },
  }));
  await page.goto(functionHash(chosen(calcTotal)));

  await expect(code(page).locator(".code-ref")).toHaveText(["Get", "init", "Put"]);
  await expect(code(page).locator(".code-text")).toHaveText(lines);
  await code(page).getByRole("link", { name: "init" }).click();
  await expect
    .poll(() => hashParams(page))
    .toStrictEqual({ ...inFunctions, file: pricePath, function: "m/order.init", line: "6" });
});

test("NAV-03。URL の関数が解析の結果になければ、文で出す。行だけがずれていれば、今の行に直す", async ({ page }) => {
  await answerAll(page);
  await page.goto(functionHash({ file: pricePath, function: "shop-api/internal/order.Gone", line: "3" }));
  await expect(page.getByRole("heading", { name: "図に出せる関数がありません", level: 2 })).toBeVisible();
  // 「変更の確認」からは、解析した後に足した関数へも移れる
  await expect(page.getByText("ヘッダーの「解析する」で解析し直してください。")).toBeVisible();

  await page.goto(functionHash({ ...chosen(calcTotal), line: "999" }));
  await expectSelected(page, calcTotal);
});

test("関数の図を読めないときは、理由を出し、読み直せる。解析の結果がなければ、その文を出す", async ({ page }) => {
  let status = serverError;
  await answerAll(page);
  await answerFunctionMap(page, ({ file, fullName }) =>
    status === ok ? { json: sampleFunctionMap(file, fullName) } : { status, json: { problem: "notAnalyzed" } },
  );
  await page.goto(functionHash(chosen(calcTotal)));
  await expect(page.getByRole("heading", { name: "関数の図を読み込めませんでした", level: 2 })).toBeVisible();

  status = ok;
  await button(page, "もう一度読み込む").click();
  await expectSelected(page, calcTotal);

  status = conflict;
  await page.goto(functionHash());
  await page.evaluate(() => localStorage.clear());
  await page.reload();
  await expect(page.getByRole("heading", { name: "使える解析の結果がありません", level: 2 })).toBeVisible();
});
