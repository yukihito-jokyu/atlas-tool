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
      { name: "ID", line: 5, users: 3, unused: false, function: "" },
      { name: "Code", line: 5, users: 1, unused: false, function: "" },
    ]),
  );

  // 欄に収まる印は、まとめずに並べる
  const marks = codeLine(page, "5").locator(".code-use");
  await expect(marks).toHaveText(["ID 3ファイルが使用", "Code 1ファイルが使用"]);
  await expect(marks.last()).toBeInViewport({ ratio: 1 });
  await expect(codeLine(page, "5").getByRole("button")).toHaveCount(0);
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

test("幅 360px で 1 行に印が 3 つあっても、名前と数を横に送らずに読める", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  const names = ["InternationalSettlementCode", "InternationalSettlementCurrency", "InternationalSettlementDate"];
  await open(page, orderCode(names.map((name) => ({ name, line: 24, users: 1, unused: false, function: "" }))));

  // 欄に収まらない印は 1 つにまとめ、押すと名前ごとの印を折り返して出す。最後の行で開いても、欄の中に見せる
  const line = codeLine(page, "24");
  await line.scrollIntoViewIfNeeded();
  const toggle = line.getByRole("button", { name: "3つの名前" });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");

  const marks = line.locator(".code-use");
  await expect(marks).toHaveText(names.map((name) => `${name} 1ファイルが使用`));
  const outside = await marks.evaluateAll((elements) =>
    elements.flatMap((element) => {
      const box = element.getBoundingClientRect();
      const body = element.closest(".code-body");
      const area = body?.getBoundingClientRect();
      const inside = area !== undefined && box.left >= area.left && box.right <= area.right && body?.scrollLeft === 0;
      return inside ? [] : [element.textContent];
    }),
  );
  expect(outside).toEqual([]);
  await Promise.all((await marks.all()).map(async (mark) => await expect(mark).toBeInViewport({ ratio: 1 })));

  await page.keyboard.press("Escape");
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(marks.first()).toBeHidden();
});

// まとめた印を置く、関数 ItemCount と、その中の行
const itemCount = 13;
const loop = 15;

// 広い画面では収まり、幅 360px では収まらない 2 つの印
function twoUses(line: number) {
  return ["Alpha", "Beta"].map((name, i) => ({ name, line, users: i + 1, unused: false, function: "" }));
}

test("まとめた印の一覧は、外を押すか、Esc を押すか、別の行を開くと閉じる", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await open(page, orderCode([...twoUses(itemCount), ...twoUses(loop)]));

  const first = codeLine(page, "13").getByRole("button", { name: "2つの名前" });
  const second = codeLine(page, "15").getByRole("button", { name: "2つの名前" });
  const firstMarks = codeLine(page, "13").locator(".code-use");
  await first.scrollIntoViewIfNeeded();

  // 一覧の中を押して、フォーカスがボタンから外れても、Esc で閉じる
  await first.click();
  await firstMarks.first().click();
  await page.keyboard.press("Escape");
  await expect(first).toHaveAttribute("aria-expanded", "false");
  await expect(firstMarks.first()).toBeHidden();

  await first.click();
  await page.locator(".code-head").click();
  await expect(first).toHaveAttribute("aria-expanded", "false");
  await expect(firstMarks.first()).toBeHidden();

  // 開ける一覧は欄の中で 1 つにする。開いた一覧が次の行のボタンに重なるので、キーボードで開く
  await first.click();
  await second.focus();
  await page.keyboard.press("Enter");
  await expect(second).toHaveAttribute("aria-expanded", "true");
  await expect(first).toHaveAttribute("aria-expanded", "false");
  await expect(firstMarks.first()).toBeHidden();
});

test("まとめた印を開いた後に、欄を広げてまとめなくなると閉じ、また狭めても閉じたまま", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await open(page, orderCode(twoUses(itemCount)));

  const line = codeLine(page, "13");
  const toggle = line.getByRole("button", { name: "2つの名前" });
  await toggle.scrollIntoViewIfNeeded();
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");

  await page.setViewportSize({ width: 1400, height: 800 });
  await expect(line.getByRole("button")).toHaveCount(0);
  await expect(line.locator(".code-uses")).not.toHaveAttribute("data-open");

  await page.setViewportSize({ width: 360, height: 800 });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(line.locator(".code-use").first()).toBeHidden();
});
