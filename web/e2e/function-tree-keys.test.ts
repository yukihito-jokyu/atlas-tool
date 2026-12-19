// FUN-02。関数の木の、枝の開閉、選び直し、キー操作
import { expect, test } from "@playwright/test";

import { hashParams } from "./file-map-helpers";
import { chooseDepth, chosen } from "./function-map-helpers";
import { calcTotal, placeOrder } from "./function-server";
import {
  callersOfCalcTotal,
  callRow,
  callTree,
  inTree,
  openSampleTree,
  outline,
  toggleOf,
  viewButton,
} from "./function-tree-helpers";

test("FUN-02。枝を 1 つずつ開閉でき、すべて閉じて、すべて開ける。図と深さを変えて戻っても、閉じた枝を保つ", async ({
  page,
}) => {
  await openSampleTree(page);
  const closeAll = page.getByRole("button", { name: "すべて閉じる" });

  await toggleOf(page, "Service\\.PlaceOrder").click();
  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAttribute("aria-expanded", "false");
  const closed = callersOfCalcTotal.filter((row) => !/Create|orders|TestPlace/u.test(row));
  expect(await outline(page)).toStrictEqual(closed);
  // 開閉では、選び直さない
  expect(hashParams(page)).toStrictEqual({ ...inTree, ...chosen(calcTotal) });

  await viewButton(page, "図").click();
  await expect(page.locator(".map-card")).toBeVisible();
  await viewButton(page, "木").click();
  expect(await outline(page)).toStrictEqual(closed);
  await chooseDepth(page, "すべて");
  // 子のある行が、閉じた枝の中にある
  await expect(callRow(page, "RegisterRoutes").locator(".call-note")).toHaveText("上の閉じた枝と同じ");
  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAttribute("aria-expanded", "false");
  await page.goBack();

  await closeAll.click();
  const openAll = page.getByRole("button", { name: "すべて開く" });
  await expect(openAll).toBeFocused();
  await expect(callRow(page, "Quote")).toHaveAttribute("aria-expanded", "false");
  expect(await outline(page)).toStrictEqual(callersOfCalcTotal.filter((row) => /^ {0,2}\S/u.test(row)));
  await toggleOf(page, "CalcTotal").click();
  expect(await outline(page)).toStrictEqual(["CalcTotal 選択中"]);

  await openAll.click();
  expect(await outline(page)).toStrictEqual(callersOfCalcTotal);
  await expect(closeAll).toBeFocused();
});

test("FUN-02。行を押すと、木のまま選び直して、木にフォーカスを移す。「戻る」で前の関数に戻る", async ({ page }) => {
  await openSampleTree(page);

  await callRow(page, "Service\\.PlaceOrder").locator(".call-name").click();

  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAttribute("aria-current", "true");
  expect(hashParams(page)).toStrictEqual({ ...inTree, ...chosen(placeOrder) });
  await expect(callTree(page)).toBeFocused();
  await expect(page.locator(".code-line[data-selected]").first()).toHaveAttribute("data-line", chosen(placeOrder).line);

  await page.goBack();
  await expect(callRow(page, "CalcTotal")).toHaveAttribute("aria-current", "true");
});

test("FUN-02。枝を閉じた後に別の関数を選び直し、元の関数に戻ると、すべての枝を開く", async ({ page }) => {
  await openSampleTree(page);
  await toggleOf(page, "Quote").click();
  await expect(callRow(page, "Quote")).toHaveAttribute("aria-expanded", "false");

  await callRow(page, "Service\\.PlaceOrder").click();
  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAttribute("aria-level", "1");
  await page.goBack();
  await expect(callRow(page, "CalcTotal")).toBeVisible();
  expect(await outline(page)).toStrictEqual(callersOfCalcTotal);
});

test("NAV-07。木は、矢印、Home、End で動き、左右で開閉し、Enter で選び直せる", async ({ page }) => {
  await openSampleTree(page, { depth: "all" });
  const activeName = async () =>
    await callTree(page).evaluate(
      (tree) => document.querySelector(`[id="${tree.getAttribute("aria-activedescendant")}"]`)?.ariaLabel,
    );
  await callTree(page).focus();
  expect(await activeName()).toMatch(/^CalcTotal /u);

  await page.keyboard.press("ArrowRight");
  expect(await activeName()).toMatch(/^Service\.PlaceOrder /u);
  await page.keyboard.press("ArrowLeft");
  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAttribute("aria-expanded", "false");
  await page.keyboard.press("ArrowDown");
  expect(await activeName()).toMatch(/^Quote /u);
  await page.keyboard.press("End");
  expect(await activeName()).toMatch(/^TestCalcTotal /u);
  await page.keyboard.press("ArrowLeft");
  expect(await activeName()).toMatch(/^CalcTotal /u);

  // 子をほかの行に出した関数では、→ で、閉じた枝も開いて、その行へ移る
  await page.keyboard.press("End");
  await page.keyboard.press("ArrowUp");
  expect(await activeName()).toContain("入口 GET /quotes");
  await page.keyboard.press("ArrowRight");
  expect(await activeName()).toContain("入口 POST /orders");
  await page.keyboard.press("ArrowRight");
  expect(await activeName()).toMatch(/^main /u);
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).function).toBe("shop-api/cmd/api.RegisterRoutes");
});

test("FUN-02。「上の閉じた枝と同じ」を押すと、選び直さずに、枝を開いて、子のある行へ移る", async ({ page }) => {
  await openSampleTree(page, { depth: "all" });
  await toggleOf(page, "Service\\.PlaceOrder").click();

  await page.getByText("上の閉じた枝と同じ").click();

  await expect(callRow(page, "RegisterRoutes").first()).toHaveAttribute("aria-selected", "true");
  await expect(callRow(page, "RegisterRoutes").first()).toHaveAttribute("aria-expanded", "true");
  expect(hashParams(page)).toStrictEqual({ ...inTree, ...chosen(calcTotal), depth: "all" });
});
