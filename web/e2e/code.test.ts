import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { answerCode, serviceCode, servicePath, tokensOf } from "./code-server";
import { answerPackages, sampleFiles } from "./packages-server";
import { answer } from "./switch-server";

const placeOrder = expected.functions.find((fn) => fn.file === servicePath && fn.name === "PlaceOrder");
const ok = 200;
// service.go の、コメントの行と、文字列のある行
const commentLine = 11;
const stringLine = 20;
const notFound = 404;
const conflict = 409;
const unprocessable = 422;
const secondInit = 5;
const pointedLine = 12;

function fileHash(file: string, fn = "") {
  const params = new URLSearchParams({ project: "shop-api", unit: "file", file });
  if (fn !== "") {
    params.set("function", fn);
  }
  return `/#/graph?${params.toString()}`;
}

function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

function line(page: Page, n: number) {
  return code(page).locator(`[data-line="${n}"]`);
}

async function open(page: Page, fn = "", body = serviceCode()) {
  await answer(page);
  await answerPackages(page);
  const asked = await answerCode(page, () => ({ status: ok, json: body }));
  await page.goto(fileHash(servicePath, fn));
  await expect(code(page).getByRole("heading")).toBeVisible();
  return asked;
}

// 画面案 Fin-Main と Fin-MainDark の色
const looks = [
  {
    colorScheme: "light",
    comment: "rgb(86, 98, 111)",
    string: "rgb(0, 120, 106)",
    selected: "rgb(225, 237, 255)",
  },
  {
    colorScheme: "dark",
    comment: "rgb(154, 173, 189)",
    string: "rgb(53, 214, 190)",
    selected: "rgb(15, 42, 61)",
  },
] as const;

test("MAP-12。コードの上に、場所、行数、関数と型の数を出す", async ({ page }) => {
  const asked = await open(page);

  const functions = expected.functions.filter((fn) => fn.file === servicePath).length;
  const types = expected.types.filter((type) => type.file === servicePath).length;
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / service.go");
  await expect(code(page)).toContainText(`${placeOrder?.endLine}行 · 関数 ${functions} · 型 ${types}`);
  expect(asked).toStrictEqual([servicePath]);
});

for (const look of looks) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("MAP-11。行番号を付け、コメントと文字列に色を付ける", async ({ page }) => {
      await open(page);

      await expect(line(page, commentLine)).toHaveText("11// Service は注文の受付をまとめる。");
      await expect(line(page, stringLine)).toHaveText('20\t\treturn nil, fmt.Errorf("validate: %w", err)');
      await expect(line(page, commentLine).getByText("// Service は注文の受付をまとめる。")).toHaveCSS(
        "color",
        look.comment,
      );
      await expect(line(page, stringLine).getByText('"validate: %w"')).toHaveCSS("color", look.string);
    });

    test("MAP-11。URL の function で選んだ関数の行に色を付ける", async ({ page }) => {
      await open(page, placeOrder?.fullName);

      const start = placeOrder?.startLine ?? 0;
      const end = placeOrder?.endLine ?? 0;
      // 選んだ関数の数行上から見せる
      await expect(line(page, start)).toBeInViewport();
      for (let n = start - 1; n <= end; n += 1) {
        const inside = n >= start && n <= end;
        // oxlint-disable-next-line no-await-in-loop -- 行の順に確かめ、外れた行の番号を出す
        await expect(line(page, n), `line ${n}`).toHaveCSS(
          "background-color",
          inside ? look.selected : "rgba(0, 0, 0, 0)",
        );
      }
    });
  });
}

test("MAP-11。関数を選んでいないときと、ファイルにない関数のときは、どの行にも色を付けない", async ({ page }) => {
  await open(page, "shop-api/internal/order.Missing");

  await expect(code(page).locator("[data-selected]")).toHaveCount(0);
});

test("NAV-07。関数でない行を指すときは、地の色を付けずに、その行だけに印を付ける", async ({ page }) => {
  await open(page);
  await page.goto(`${fileHash(servicePath)}&line=${pointedLine}`);

  await expect(code(page).locator("[aria-current]")).toHaveCount(1);
  await expect(line(page, pointedLine)).toHaveAttribute("aria-current", "location");
  await expect(line(page, pointedLine)).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  const mark = await line(page, pointedLine).evaluate((row) => getComputedStyle(row, "::before").width);
  expect(mark).toBe("3px");
});

test("MAP-11。同じ名前の関数が複数あるときは、URL の line で始まる行の関数に色を付ける", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const lines = ["package order", "", "func init() {}", "", "func init() {}"].map((text) => tokensOf(text));
  const init = "shop-api/internal/order.init";
  const functions = [
    { fullName: init, startLine: 3, endLine: 3 },
    { fullName: init, startLine: secondInit, endLine: secondInit },
  ];
  await answerCode(page, () => ({ status: ok, json: { lines, functions, types: 0, changed: false } }));
  await page.goto(`${fileHash(servicePath, init)}&line=${secondInit}`);

  await expect(line(page, secondInit)).toHaveAttribute("data-selected");
  await expect(code(page).locator("[data-selected]")).toHaveCount(1);
});

test("解析の後に書き換えたファイルは、行がずれうることを知らせる", async ({ page }) => {
  await open(page, placeOrder?.fullName, { ...serviceCode(), changed: true });

  await expect(code(page)).toContainText("解析の後に書き換えられています");
});

const problems = [
  { status: notFound, json: {}, title: "プロジェクトが見つかりません" },
  { status: conflict, json: { problem: "notAnalyzed" }, title: "使える解析の結果がありません" },
  { status: unprocessable, json: { problem: "notInAnalysis" }, title: "このファイルは解析の結果にありません" },
  { status: unprocessable, json: { problem: "unreadable" }, title: "ファイルを読めませんでした" },
  { status: unprocessable, json: { problem: "tooLarge" }, title: "ファイルが大きすぎて出せません" },
];

for (const problem of problems) {
  test(`コードを出せない理由を出す: ${problem.title}`, async ({ page }) => {
    await answer(page);
    await answerPackages(page);
    await answerCode(page, () => problem);
    await page.goto(fileHash(servicePath));

    await expect(page.getByRole("heading", { name: problem.title, level: 2 })).toBeVisible();
  });
}

test("file を選ばずにファイルの単位を開き、選ぶファイルもないときは、コードを出さず、ファイルを選ぶよう出す", async ({
  page,
}) => {
  await answer(page);
  await answerPackages(page);
  await page.route("/api/projects/*/files", (route) => route.fulfill({ json: { ...sampleFiles(), mostUsed: "" } }));
  await page.goto("/#/graph?project=shop-api&unit=file");

  await expect(page.getByRole("heading", { name: "ファイルを選んでいません", level: 2 })).toBeVisible();
  await expect(code(page)).toHaveCount(0);
});
