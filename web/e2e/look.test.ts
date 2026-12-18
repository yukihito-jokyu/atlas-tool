import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

// 期待する値は、晴天の tokens.json の ground と ink
const looks = [
  { colorScheme: "light", ground: "rgb(241, 247, 255)", ink: "rgb(11, 18, 21)" },
  { colorScheme: "dark", ground: "rgb(8, 18, 26)", ink: "rgb(234, 242, 250)" },
] as const;

async function readBody(page: Page) {
  return await page.evaluate(() => {
    const style = getComputedStyle(document.body);
    return { background: style.backgroundColor, color: style.color };
  });
}

// 書体のファイルが読めないと、指定した名前のまま、ほかの書体で描かれる。そのため、読み込めた書体を見る
async function readLoadedPlemolWeights(page: Page) {
  return await page.evaluate(async () => {
    await document.fonts.ready;
    return [...document.fonts]
      .filter((face) => face.family.replaceAll('"', "") === "PlemolJP" && face.status === "loaded")
      .map((face) => face.weight)
      .toSorted();
  });
}

for (const look of looks) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("画面の地と文字が、晴天の色で、PlemolJP で出る", async ({ page }) => {
      await page.goto("/#/graph");
      await expect(page.getByRole("heading", { name: "atlas" })).toBeVisible();

      expect(await readBody(page)).toStrictEqual({ background: look.ground, color: look.ink });
      expect(await readLoadedPlemolWeights(page)).toStrictEqual(["500", "700"]);
    });
  });
}
