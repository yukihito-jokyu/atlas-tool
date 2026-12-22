import { expect, test } from "@playwright/test";

import { answerCode, sampleCode } from "./code-server";
import { answerEntry, sampleSteps } from "./entry-server";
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
