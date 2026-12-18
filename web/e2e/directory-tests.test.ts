import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

// 入口の手前で、テストの線と通常の線が重なる 24px の中ほど
const sharedPart = 12;

async function open(page: Page) {
  await answer(page);
  await answerPackages(page);
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
}

test("MAP-07。テストの線と同じ入口に入る通常の線は、終わりまで通常の色で見える", async ({ page }) => {
  await open(page);
  const plain = page.locator('.map-line[data-from="shop-api/internal/order"][data-to="shop-api/internal/model"]');
  await expect(plain).toHaveClass(/map-line-plain/u);

  const top = await plain.evaluate((path, length) => {
    if (!(path instanceof SVGPathElement)) {
      throw new TypeError("not a path");
    }
    const point = path.getPointAtLength(path.getTotalLength() - length);
    const svg = path.closest("svg")?.getBoundingClientRect() ?? new DOMRect();
    const hit = document.elementFromPoint(svg.left + point.x, svg.top + point.y);
    return hit === null ? "" : hit.getAttribute("class");
  }, sharedPart);

  expect(top).toBe("map-line map-line-plain");
});
