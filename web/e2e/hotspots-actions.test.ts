// 「注意するファイル」で、選んだファイルの「できること」（HOT-09、#103）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";
import { answer, fillerPath, hash, orderPath, pricePath } from "./hotspots-server";

// testdata/sample の答え。order.go だけ、使われていない関数 ItemCount の印を持つ
function codeOf(file: string): CodeResponse {
  return file === orderPath ? { ...sampleCode(file), uses: expected.nameUses[orderPath] } : sampleCode(file);
}

async function open(page: Page, file: string, code: (file: string) => CodeResponse = codeOf) {
  await answer(page);
  await answerCode(page, (asked) => ({ status: 200, json: code(asked) }));
  await page.goto(`${hash}&file=${encodeURIComponent(file)}`);
}

function actions(page: Page) {
  return page.getByRole("region", { name: /でできること/u });
}

// できることごとに「題: 説明」を返す
async function actionsOf(page: Page) {
  return await actions(page)
    .getByRole("listitem")
    .evaluateAll((items: HTMLElement[]) =>
      items.map(
        (item) => `${item.querySelector("a")?.textContent}: ${item.querySelector(".hotspot-action-text")?.textContent}`,
      ),
    );
}

test("テストがなく、使われていない関数があるファイルで、2 つのできることを出す", async ({ page }) => {
  await open(page, orderPath);

  // 画面案 Fin-Hotspot の文
  const found = actions(page);
  await expect(found.getByRole("heading", { name: "model/order.go でできること 2件" })).toBeVisible();
  await expect(found.getByText("2件")).toBeVisible();
  await expect
    .poll(async () => await actionsOf(page))
    .toEqual([
      "テストを足す: 4ファイルが使っていますが、テストがありません",
      "ItemCount を消せるか確かめる: どのファイルからも呼ばれていません。外のリポジトリから使われていなければ消せます",
    ]);

  // テストを足すは、使っているファイルが見える「つながり」のファイルの単位へ移る
  await expect(found.getByRole("link", { name: "テストを足す" })).toHaveAttribute(
    "href",
    `#/graph?project=shop-api&unit=file&file=${encodeURIComponent(orderPath)}`,
  );

  // 消せるか確かめるは、呼んでいる所が見える「つながり」の関数の単位で、その関数を選ぶ
  await found.getByRole("link", { name: "ItemCount を消せるか確かめる" }).click();
  await expect(page).toHaveURL(/#\/graph\?/u);
  const params = new URL(page.url().replace("#/graph", "")).searchParams;
  expect(Object.fromEntries(params)).toEqual({
    project: "shop-api",
    unit: "function",
    file: orderPath,
    function: "(*shop-api/internal/model.Order).ItemCount",
    line: "13",
  });
});

test("テストがあり、使われていない関数もないファイルでは、その旨を出す", async ({ page }) => {
  await open(page, pricePath);

  const found = actions(page);
  await expect(found.getByRole("heading", { name: "order/price.go でできること 0件" })).toBeVisible();
  await expect(found.getByText("0件")).toBeVisible();
  await expect(found.getByText("テストがあり、使われていない関数もありません。")).toBeVisible();
  await expect(found.getByRole("listitem")).toHaveCount(0);
});

test("どのファイルも使っていないファイルと、export していない関数では、文を変える", async ({ page }) => {
  const file = fillerPath(1);
  await open(page, file, (asked) =>
    asked === file
      ? {
          ...sampleCode(asked),
          lines: Array.from({ length: 5 }, () => []),
          functions: [{ fullName: "shop-api/internal/gen.helper", startLine: 3, endLine: 5 }],
          uses: [{ name: "helper", line: 3, users: 0, unused: true, function: "shop-api/internal/gen.helper" }],
        }
      : codeOf(asked),
  );

  await expect
    .poll(async () => await actionsOf(page))
    .toEqual([
      "テストを足す: テストがありません",
      "helper を消せるか確かめる: どのファイルからも呼ばれていません。export していないので、外のリポジトリからも使えません",
    ]);
});

// func First() {}; func Second[T any]() {} と、func (*A[T]) Reset() {}; func (*B[T]) Reset() {}; func (*C[T]) Reset() {}
const sameLines = { first: 3, reset: 6 };

function oneLine(fullName: string, line: number) {
  return { fullName, startLine: line, endLine: line };
}

// 消せるか確かめるごとに「題 → 移る先の関数 行」を返す
async function unusedLinksOf(page: Page) {
  return await actions(page)
    .getByRole("link", { name: /を消せるか確かめる$/u })
    .evaluateAll((found: HTMLAnchorElement[]) =>
      found.map((link) => {
        const params = new URLSearchParams(link.hash.replace(/^#\/graph\?/u, ""));
        return `${link.textContent} → ${params.get("function")} ${params.get("line")}`;
      }),
    );
}

test("同じ行に宣言した関数と、別の型の同じ名前のメソッドは、それぞれの関数へ移る", async ({ page }) => {
  const file = fillerPath(1);
  const { first, reset } = sameLines;
  await open(page, file, (asked) =>
    asked === file
      ? {
          ...sampleCode(asked),
          lines: Array.from({ length: reset }, () => []),
          functions: [
            oneLine("shop-api/internal/gen.First", first),
            oneLine("shop-api/internal/gen.Second", first),
            oneLine("(*shop-api/internal/gen.A[T]).Reset", reset),
            oneLine("(*shop-api/internal/gen.B[T]).Reset", reset),
            oneLine("(*shop-api/internal/gen.C[T]).Reset", reset),
          ],
          uses: [
            { name: "First", line: first, users: 0, unused: true, function: "shop-api/internal/gen.First" },
            { name: "Second", line: first, users: 0, unused: true, function: "shop-api/internal/gen.Second" },
            // A の Reset は使われていて、B と C の Reset だけが使われていない
            { name: "Reset", line: reset, users: 1, unused: false, function: "" },
            { name: "Reset", line: reset, users: 0, unused: true, function: "(*shop-api/internal/gen.B[T]).Reset" },
            { name: "Reset", line: reset, users: 0, unused: true, function: "(*shop-api/internal/gen.C[T]).Reset" },
          ],
        }
      : codeOf(asked),
  );

  await expect
    .poll(async () => await unusedLinksOf(page))
    .toEqual([
      "First を消せるか確かめる → shop-api/internal/gen.First 3",
      "Second を消せるか確かめる → shop-api/internal/gen.Second 3",
      // 同じ名前が並ぶときだけ、リンクの名前で区別できるように型を添える
      "B[T].Reset を消せるか確かめる → (*shop-api/internal/gen.B[T]).Reset 6",
      "C[T].Reset を消せるか確かめる → (*shop-api/internal/gen.C[T]).Reset 6",
    ]);
});

test("関数のないファイルでは、テストを足すを出さない", async ({ page }) => {
  // 関数がなく、いつもテストなしになる、型だけのファイル
  await open(page, fillerPath(1));

  const found = actions(page);
  await expect(found.getByText("0件")).toBeVisible();
  await expect(found.getByText("関数がないので、足すテストも、使われていない関数もありません。")).toBeVisible();
});

test("コードを読めるまでは出さず、読み直して読めたら出す", async ({ page }) => {
  await answer(page);
  let fail = true;
  await answerCode(page, (file) => (fail ? { status: 500, json: {} } : { status: 200, json: codeOf(file) }));
  await page.goto(`${hash}&file=${encodeURIComponent(orderPath)}`);

  const retry = page.getByRole("button", { name: "もう一度読み込む" });
  await expect(retry).toBeVisible();
  await expect(actions(page)).toHaveCount(0);

  fail = false;
  await retry.click();
  await expect(actions(page).getByText("2件")).toBeVisible();
  await expect(page.getByRole("region", { name: "コード" })).toBeVisible();
});

test("ほかのファイルを選ぶと、そのファイルのできることに変わる", async ({ page }) => {
  await open(page, orderPath);
  await expect(actions(page).getByText("2件")).toBeVisible();

  await page.getByRole("button", { name: pricePath }).click();
  await expect(actions(page).getByRole("heading", { name: "order/price.go でできること 0件" })).toBeVisible();
  await expect(actions(page).getByText("0件")).toBeVisible();
});
