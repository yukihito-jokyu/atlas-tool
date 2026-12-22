import { expect, test } from "@playwright/test";

import { answerCode, sampleCode } from "./code-server";
import { answerEntry, sampleEntries, sampleSteps } from "./entry-server";
import { textProblemsIn } from "./overlaps";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;
const phone = 390;
// コードを、呼ばれる順の上に回す幅
const stacked = 1024;
const height = 900;

for (const width of [phone, stacked]) {
  test(`幅 ${width} で、コードと呼ばれる順の文字が重ならず、はみ出さない`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await answer(page);
    await answerPackages(page);
    await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
    await answerEntry(page);
    await page.goto("/#/entry?project=shop-api");
    await expect(page.getByRole("tree", { name: "呼ばれる順" }).getByRole("treeitem")).toHaveCount(
      sampleSteps("POST /orders").length,
    );

    // コードを上に回したときも、送った先でコードと行が重ならない
    await page.evaluate(() => globalThis.scrollTo(0, document.documentElement.scrollHeight));
    const { problems } = await textProblemsIn(page, ".entry");
    expect(problems).toStrictEqual([]);
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(wide).toBe(0);
  });
}

// 長いパスは、ボタンの中で省き、画面の外へ出さない
const repeats = 15;
test("幅 375 で長いパスの入口を選んでも、入口のボタンがはみ出さない", async ({ page }) => {
  const width = 375;
  await page.setViewportSize({ width, height });
  const path = `/${"registration".repeat(repeats)}`;
  const [health] = sampleSteps("GET /health");
  const at = sampleEntries.findIndex((entry) => entry.path === "/health");
  const registered = sampleEntries[at];
  if (registered === undefined) {
    throw new Error("sample has GET /health");
  }
  const entries = sampleEntries.with(at, { ...registered, path });
  await answer(page);
  await answerPackages(page);
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
  await answerEntry(page, () => ({ entries, selected: at, steps: health ? [health] : [], tests: [], unsure: [] }));
  await page.goto(`/#/entry?project=shop-api&at=cmd%2Fapi%2Fmain.go%3A20&method=GET&path=${encodeURIComponent(path)}`);

  const button = page.getByRole("button", { name: `入口 GET ${path}` });
  await expect(button).toBeVisible();
  const right = await button.evaluate((el) => el.getBoundingClientRect().right);
  expect(right).toBeLessThanOrEqual(width);
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide).toBe(0);
});
