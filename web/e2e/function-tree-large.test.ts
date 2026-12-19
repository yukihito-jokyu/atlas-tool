// NFR-01。深い木と、呼び合いの多い木
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { functionMapOf } from "./function-server";
import { callTree, openTree, outline, rowsOf } from "./function-tree-helpers";

const deepStages = 400;
const dense = 30;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 60;
const longName = "handlePaymentConfirmationFromTheExternalProvider";

// 行の中の部品が、行からはみ出さず、互いに重ならず、名前と段を読める幅があるか
async function problemsIn(page: Page) {
  return await callTree(page).evaluate(async (tree) => {
    await document.fonts.ready;
    const least = 48;
    const found: string[] = [];
    const inTree = tree.getBoundingClientRect();
    for (const row of tree.querySelectorAll('[role="treeitem"]')) {
      const rects = [...row.children].map((part) => part.getBoundingClientRect()).filter(({ width }) => width > 0);
      const name = row.querySelector(".call-name");
      const step = row.querySelector(
        '.call-badge:is([data-kind="direct"], [data-kind="indirect"], [data-kind="selected"])',
      );
      if (name === null || (name.scrollWidth > name.clientWidth && name.clientWidth < least)) {
        found.push(`narrow ${row.ariaLabel}`);
      }
      if (step === null || step.scrollWidth > step.clientWidth) {
        found.push(`cut ${row.ariaLabel}`);
      }
      const edges = [inTree.left, ...rects.flatMap(({ left, right }) => [left, right]), inTree.left + tree.clientWidth];
      if (edges.some((edge, i) => edge > (edges[i + 1] ?? edge) + 1)) {
        found.push(`overlap ${row.ariaLabel}`);
      }
    }
    return found;
  });
}

// 1100 は、左の 2 つの欄を開いたままで、図の欄が最も狭くなる幅
for (const { width } of [{ width: 1440 }, { width: 1100 }]) {
  test(`NFR-01。幅 ${width} で、数百段の木の端まで、見えている行だけを描き、名前と段を読める`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const steps = Array.from({ length: deepStages + 1 }, (_, i) => ({
      name: i === deepStages ? longName : `Step${i}`,
      depth: i,
    }));
    const calls = steps.slice(1).map(({ name, depth }) => `${name} > Step${depth - 1}`);
    // 深い所から、浅い段の関数も呼ぶ
    const far = steps.at(-1 - 1)?.name ?? "";
    await openTree(page, { ...functionMapOf(steps, [...calls, `Step3 > ${far}`]), depth: 0 }, { depth: "all" });
    await expect(callTree(page).getByRole("treeitem").first()).toBeVisible();
    expect(await problemsIn(page)).toStrictEqual([]);

    await callTree(page).focus();
    await page.keyboard.press("End");

    const last = callTree(page).getByRole("treeitem", { name: new RegExp(`^${longName} `, "u") });
    await expect(last).toBeInViewport({ ratio: 1 });
    await expect(last).toHaveAttribute("aria-level", String(deepStages + 1));
    expect(await problemsIn(page)).toStrictEqual([]);
    expect(await callTree(page).getByRole("treeitem").count()).toBeLessThan(maxRendered);
    // 字下げを止めた先でも、行の深さがわかる
    await expect(last.locator(".call-level")).toHaveText(`深さ ${deepStages}`);
    const rows = await rowsOf(page);
    expect(rows).toHaveLength(deepStages + 1 + 1);
    expect(rows.find(({ text }) => text.includes("くり返し"))).toMatchObject({
      text: "Step3 3 段先 くり返し",
      level: deepStages + 1,
    });
  });
}

test("NFR-01。すべてが互いに呼び合っても、行は、呼び出しの数だけで終わる", async ({ page }) => {
  const functions = Array.from({ length: dense }, (_, i) => ({ name: `F${i}`, depth: Math.min(i, 1) }));
  const calls = functions.flatMap(({ name: from }) => functions.map(({ name: to }) => `${from} > ${to}`));

  await openTree(page, functionMapOf(functions, calls), { depth: "all" });

  expect(await outline(page)).toHaveLength(calls.length + 1);
});
