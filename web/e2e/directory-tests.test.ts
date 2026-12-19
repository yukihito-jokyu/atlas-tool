import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { PackagesResponse } from "../src/api-types";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

// WCAG 1.4.11 が状態を示す部品に求める差
const enough = 3;
// 入口の手前で、テストの線と通常の線が重なる 24px の中ほど
const sharedPart = 12;
const channel = { max: 255, linear: 0.04045, slope: 12.92, offset: 0.055, gamma: 2.4 };
const weight = { r: 0.2126, g: 0.7152, b: 0.0722 };
const flare = 0.05;

async function open(page: Page) {
  await answer(page);
  await answerPackages(page);
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
}

function hideTests(page: Page) {
  return page.getByRole("switch", { name: "テストを隠す" });
}

function linear(value: string) {
  const v = Number(value) / channel.max;
  return v <= channel.linear ? v / channel.slope : ((v + channel.offset) / (1 + channel.offset)) ** channel.gamma;
}

function luminance(color: string) {
  const [r = "0", g = "0", b = "0"] = color.match(/\d+/gu) ?? [];
  return weight.r * linear(r) + weight.g * linear(g) + weight.b * linear(b);
}

async function thumbContrast(page: Page) {
  const [track, thumb] = await hideTests(page).evaluate((input) => [
    getComputedStyle(input).backgroundColor,
    getComputedStyle(input, "::before").backgroundColor,
  ]);
  const [a, b] = [luminance(track ?? ""), luminance(thumb ?? "")];
  return (Math.max(a, b) + flare) / (Math.min(a, b) + flare);
}

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`${colorScheme} の OS 設定`, () => {
    test.use({ colorScheme });

    test("DIR-06。「テストを隠す」のつまみは、オフでもオンでも地と 3:1 以上の差で見分けられる", async ({ page }) => {
      await open(page);

      expect(await thumbContrast(page)).toBeGreaterThanOrEqual(enough);
      await hideTests(page).click();
      await expect(hideTests(page)).toBeChecked();
      expect(await thumbContrast(page)).toBeGreaterThanOrEqual(enough);
    });
  });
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

test("MAP-07。テストのファイルだけのパッケージを選ぶと、ほかの箱と同じ青い枠で示す", async ({ page }) => {
  await answer(page);
  const json: PackagesResponse = {
    packages: [
      { path: "m/api", dir: "api", files: 2, functions: 2, testFiles: 1, testImports: [] },
      { path: "m/e2e", dir: "e2e", files: 3, functions: 0, testFiles: 3, testImports: ["m/api"] },
    ],
    imports: [],
    selected: "m/e2e",
    impacts: [],
  };
  await page.route("/api/projects/*/packages*", (route) => route.fulfill({ json }));
  await page.goto("/#/graph?project=shop-api&package=m%2Fe2e");
  const selected = page.locator('.map-box[aria-pressed="true"]');
  await expect(selected).toHaveAttribute("data-test", "");

  const [border, link] = await selected.evaluate((element) => [
    getComputedStyle(element).borderTopColor,
    getComputedStyle(element).getPropertyValue("--link"),
  ]);
  const probe = await page.evaluate((color) => {
    const element = document.createElement("div");
    element.style.color = color;
    document.body.append(element);
    const value = getComputedStyle(element).color;
    element.remove();
    return value;
  }, link ?? "");
  expect(border).toBe(probe);
});
