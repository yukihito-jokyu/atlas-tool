// 「注意するファイル」のコードに添える、名前を使っているファイルの数（HOT-08、#102）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeResponse, CodeUse } from "../src/api-types";
import { answerCode, sampleCode, tokensOf } from "./code-server";
import { answer, hash, orderPath } from "./hotspots-server";

// testdata/sample の internal/model/order.go
const orderLines = [
  "package model",
  "",
  "// Order は1件の注文。",
  "type Order struct {",
  "\tID     string",
  "\tUserID string",
  "\tItems  []Item",
  "\tTotal  int",
  "\tStatus string",
  "}",
  "",
  "// ItemCount は明細の点数を返す。",
  "func (o *Order) ItemCount() int {",
  "\tn := 0",
  "\tfor _, it := range o.Items {",
  "\t\tn += it.Qty",
  "\t}",
  "\treturn n",
  "}",
  "",
  "// IsPaid は決済済みかを返す。",
  "func (o *Order) IsPaid() bool {",
  '\treturn o.Status == "paid"',
  "}",
];

function orderCode(uses: CodeUse[], changed = false): CodeResponse {
  return { ...sampleCode(orderPath), lines: orderLines.map((line) => tokensOf(line)), changed, uses };
}

async function open(page: Page, code: CodeResponse) {
  await answer(page);
  await answerCode(page, (file) => ({ status: 200, json: file === orderPath ? code : sampleCode(file) }));
  await page.goto(`${hash}&file=${encodeURIComponent(orderPath)}`);
}

function codeLine(page: Page, n: string) {
  return page.getByRole("region", { name: "コード" }).locator(`.code-line[data-line="${n}"]`);
}

// 印のある行ごとに「行: 印」を返す
async function marksOf(page: Page) {
  return await page
    .locator(".code-line[data-used]")
    .evaluateAll((lines: HTMLElement[]) =>
      lines.map((line) => `${line.dataset.line}: ${line.querySelector(".code-uses")?.textContent}`),
    );
}

const caption = "右の印は、その名前を使っているファイルの数です。";

test("型、関数、フィールドに使っているファイルの数を、使われていない関数に印を添える", async ({ page }) => {
  await open(page, orderCode(expected.nameUses[orderPath]));

  // 画面案 Fin-Hotspot の数。フィールドは、画面案にない ID、UserID、Items、Status にも付ける。印のない行は、地の色を付けない
  await expect
    .poll(async () => await marksOf(page))
    .toEqual([
      "4: 4ファイルが使用",
      "5: 3ファイルが使用",
      "6: 3ファイルが使用",
      "7: 2ファイルが使用",
      "8: 2ファイルが使用",
      "9: 1ファイルが使用",
      "13: 使われていません",
      "22: 1ファイルが使用",
    ]);
  await expect(codeLine(page, "13").locator(".code-use")).toHaveAttribute("data-unused", "true");
  await expect(codeLine(page, "22").locator(".code-use")).not.toHaveAttribute("data-unused");
  await expect(page.getByText(caption)).toBeVisible();
});

test("1 行に印が 2 つ以上あるときは、名前を添える", async ({ page }) => {
  await open(
    page,
    orderCode([
      { name: "ID", line: 5, users: 3, unused: false },
      { name: "Code", line: 5, users: 1, unused: false },
    ]),
  );

  await expect(codeLine(page, "5").locator(".code-use")).toHaveText(["ID 3ファイルが使用", "Code 1ファイルが使用"]);
});

test("解析の後に書き換えたファイルには、印と説明を出さない", async ({ page }) => {
  await open(page, orderCode(expected.nameUses[orderPath], true));

  await expect(page.getByText("解析の後に書き換えられています。", { exact: false })).toBeVisible();
  await expect(page.locator(".code-use")).toHaveCount(0);
  await expect(page.locator(".code-line[data-used]")).toHaveCount(0);
  await expect(page.getByText(caption)).toHaveCount(0);
  await expect(page.getByRole("link", { name: "つながりで見る" })).toBeVisible();
});

test("欄より長い行でも、印は横に送らずに見える", async ({ page }) => {
  const id = "\tID     string";
  const long = `${id} // ${"長い説明".repeat(orderLines.length)}`;
  await open(page, {
    ...orderCode(expected.nameUses[orderPath]),
    lines: orderLines.map((line) => tokensOf(line === id ? long : line)),
  });

  const mark = codeLine(page, "5").locator(".code-use");
  await expect(mark).toBeInViewport();
  const inside = await mark.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const body = element.closest(".code-body")?.getBoundingClientRect();
    return body !== undefined && box.left >= body.left && box.right <= body.right;
  });
  expect(inside).toBe(true);
});
