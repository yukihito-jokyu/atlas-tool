import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { answerCode, serviceCode } from "./code-server";
import { fileBox, hashParams } from "./file-map-helpers";
import { answerPackages, sampleFileMap } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;

test.use({ viewport: { width: 1440, height: 900 } });

async function expectSelectedInView(page: Page, path: string) {
  const box = fileBox(page, path);
  await expect(box).toHaveAttribute("aria-pressed", "true");
  await expect
    .poll(async () => {
      const area = await page.locator(".map-scroll").boundingBox();
      const rect = await box.boundingBox();
      return area !== null && rect !== null && rect.x >= area.x && rect.x + rect.width <= area.x + area.width;
    })
    .toBe(true);
}

test("MAP-14。図を出したときと選び直したときに、選んだファイルの箱が図の欄の中に見える", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, () => ({ status: ok, json: serviceCode() }));
  await page.goto("/#/graph?project=shop-api&unit=file");

  await expect.poll(() => hashParams(page).file).toBe(expected.firstFile);
  await expectSelectedInView(page, expected.firstFile);

  const deepest = (sampleFileMap(expected.firstFile).users ?? []).toSorted((a, b) => b.depth - a.depth)[0];
  if (deepest === undefined) {
    throw new Error("使っている側がない");
  }
  await fileBox(page, deepest.path).click();
  await expectSelectedInView(page, deepest.path);
});
