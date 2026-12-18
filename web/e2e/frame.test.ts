import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

import type { ProjectItem } from "../src/api-types";

const menuItems = [
  "つながり",
  "変更の確認",
  "入口から見る",
  "注意するファイル",
  "読む順番",
  "構造のルール",
  "プロジェクトの設定",
];

// 押せるものの数より多ければ、どこかで行き止まりになっている
const maxTabs = 20;

function menu(page: Page) {
  return page.getByRole("navigation", { name: "機能" });
}

async function tabUntilFocused(page: Page, target: Locator, remaining = maxTabs): Promise<void> {
  if (remaining === 0) {
    throw new Error("Tab を押しても、目当ての場所に移らない");
  }
  await page.keyboard.press("Tab");
  if (await target.evaluate((element) => element === document.activeElement)) {
    return;
  }
  await tabUntilFocused(page, target, remaining - 1);
}

test("ヘッダーに、プロジェクトの一覧、プロジェクト名、検索、解析するが出る", async ({ page }) => {
  await page.goto("/#/graph");

  const header = page.getByRole("banner");
  await expect(header.getByRole("link", { name: "プロジェクトの一覧へ" })).toBeVisible();
  await expect(header.getByRole("link", { name: /shop-api/u })).toBeVisible();
  await expect(header.getByRole("link", { name: "ファイルや関数を探す" })).toBeVisible();
  await expect(header.getByRole("link", { name: "解析する" })).toBeVisible();
});

test("左のメニューに 7 つの画面が並び、今いる「つながり」が示される", async ({ page }) => {
  await page.goto("/#/graph");

  const links = menu(page).getByRole("link");
  await expect(links).toHaveCount(menuItems.length);
  await Promise.all(menuItems.map((name, index) => expect(links.nth(index)).toHaveAccessibleName(name)));
  await expect(menu(page).getByRole("link", { name: "つながり", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(menu(page).locator("[aria-current]")).toHaveCount(1);
});

for (const name of menuItems.slice(1)) {
  test(`メニューの「${name}」を押すと、その画面に移り、メニューで示される`, async ({ page }) => {
    await page.goto("/#/graph");

    await menu(page).getByRole("link", { name, exact: true }).click();

    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
    await expect(menu(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
    await expect(menu(page).locator("[aria-current]")).toHaveCount(1);
  });
}

test("キーボードだけで、メニューを移って開ける", async ({ page }) => {
  await page.goto("/#/graph");
  const target = menu(page).getByRole("link", { name: "読む順番", exact: true });

  await tabUntilFocused(page, target);
  const ring = await target.evaluate((element) => {
    const style = getComputedStyle(element);
    return { style: style.outlineStyle, width: style.outlineWidth };
  });
  expect(ring).toStrictEqual({ style: "solid", width: "2px" });

  await page.keyboard.press("Enter");

  await expect(page.getByRole("heading", { name: "読む順番", exact: true })).toBeVisible();
  await expect(target).toHaveAttribute("aria-current", "page");
});

test("左上の atlas-tool から、プロジェクトの一覧へ移る", async ({ page }) => {
  const project: ProjectItem = {
    name: "shop-api",
    location: "~/work/shop-api",
    state: "notAnalyzed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  };
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [project] } }));
  await page.goto("/#/graph");

  await page.getByRole("link", { name: "プロジェクトの一覧へ" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  await expect(menu(page)).toHaveCount(0);
});
