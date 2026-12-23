import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ProjectsResponse } from "../src/api-types";

// seiten.css の --ground の明と暗
const light = "rgb(241, 247, 255)";
const dark = "rgb(8, 18, 26)";

const projects: ProjectsResponse = {
  projects: [
    { name: "shop-api", location: "~/work/shop-api", state: "notAnalyzed", goVersion: "", files: 0, finished: "" },
  ],
};

const ground = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
const choice = (page: Page, name: string) =>
  page.getByRole("radiogroup", { name: "明るさ" }).getByRole("radio", { name: new RegExp(`^${name}`, "u") });

test.beforeEach(async ({ page }) => {
  await page.route("/api/projects", (route) => route.fulfill({ json: projects }));
});

test("初めは端末に合わせ、端末の明暗を変えると切り替わる", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/#/settings");

  await expect(page.getByRole("heading", { name: "全体の設定", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "表示", level: 2 })).toBeVisible();
  await expect(choice(page, "端末に合わせる")).toBeChecked();
  await expect(choice(page, "明")).not.toBeChecked();
  await expect(choice(page, "暗")).not.toBeChecked();
  await expect.poll(() => ground(page)).toBe(light);

  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(() => ground(page)).toBe(dark);

  await page.emulateMedia({ colorScheme: "light" });
  await expect.poll(() => ground(page)).toBe(light);
});

test("暗を選ぶと、端末が明でも、ほかの画面も暗になり、開き直しても残る", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/#/projects");
  await page.getByRole("link", { name: "全体の設定" }).click();

  await choice(page, "暗").check();
  await expect.poll(() => ground(page)).toBe(dark);

  await page.getByRole("link", { name: "プロジェクトの一覧へ", exact: true }).click();
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  await expect.poll(() => ground(page)).toBe(dark);

  await page.goto("/#/project-settings?project=shop-api");
  await expect(page.getByRole("heading", { name: "プロジェクトの設定", level: 1 })).toBeVisible();
  await expect.poll(() => ground(page)).toBe(dark);

  await page.reload();
  await expect.poll(() => ground(page)).toBe(dark);
  await page.goto("/#/settings");
  await expect(choice(page, "暗")).toBeChecked();
});

test("明を選ぶと、端末が暗でも明になり、開き直しても残る", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/#/settings");
  await expect.poll(() => ground(page)).toBe(dark);

  await choice(page, "明").check();
  await expect.poll(() => ground(page)).toBe(light);

  await page.reload();
  await expect(choice(page, "明")).toBeChecked();
  await expect.poll(() => ground(page)).toBe(light);

  await choice(page, "端末に合わせる").check();
  await expect.poll(() => ground(page)).toBe(dark);
  await page.reload();
  await expect(choice(page, "端末に合わせる")).toBeChecked();
  await expect.poll(() => ground(page)).toBe(dark);
});

test("別のタブで選び直すと、開いているタブの色も替わる", async ({ page, context }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/#/projects");
  await expect.poll(() => ground(page)).toBe(light);

  const other = await context.newPage();
  await other.goto("/#/settings");
  await choice(other, "暗").check();

  await expect.poll(() => ground(page)).toBe(dark);
});

test("別のタブで保存領域を消すと、開いているタブも端末に合わせる", async ({ page, context }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/#/settings");
  await choice(page, "暗").check();
  await expect.poll(() => ground(page)).toBe(dark);

  const other = await context.newPage();
  await other.goto("/#/projects");
  await other.evaluate(() => localStorage.clear());

  await expect.poll(() => ground(page)).toBe(light);
  await expect(choice(page, "端末に合わせる")).toBeChecked();
});

test("覚えられないブラウザでも、開いている間は選んだ明暗にする", async ({ page }) => {
  await page.addInitScript(() => {
    Storage.prototype.setItem = () => {
      throw new DOMException("quota", "QuotaExceededError");
    };
  });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/#/settings");

  await choice(page, "暗").check();
  await expect(choice(page, "暗")).toBeChecked();
  await expect.poll(() => ground(page)).toBe(dark);

  await page.reload();
  await expect(choice(page, "端末に合わせる")).toBeChecked();
  await expect.poll(() => ground(page)).toBe(light);
});

// 見出しとボタンを横に並べると収まらない幅
const narrowWidths = { 最も狭い: 320, 小さいスマートフォンの: 375 };

for (const [name, width] of Object.entries(narrowWidths)) {
  test(`${name}幅でも見出しは 1 行のまま、戻るボタンは見出しの行に収まる`, async ({ page }) => {
    await page.setViewportSize({ width, height: 700 });
    await page.goto("/#/settings");

    const heading = page.getByRole("heading", { name: "全体の設定", level: 1 });
    await expect(heading).toBeVisible();
    const lines = await heading.evaluate((el) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      return range.getClientRects().length;
    });
    expect(lines).toBe(1);

    const fits = await page.locator(".settings-head").evaluate((row) => {
      const back = row.querySelector(".settings-back");
      if (back === null) {
        return false;
      }
      const outer = row.getBoundingClientRect();
      const inner = back.getBoundingClientRect();
      return inner.left >= outer.left && inner.right <= outer.right;
    });
    expect(fits).toBe(true);
  });
}
