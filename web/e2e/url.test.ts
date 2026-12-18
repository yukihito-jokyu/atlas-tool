import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

// 深さの切り替えは、「つながり」の本物の画面ができるまでの仮のもの
function depth(page: Page, name: string) {
  return page.getByRole("group", { name: "たどる深さ" }).getByRole("button", { name, exact: true });
}

async function expectDepth(page: Page, name: string) {
  await expect(depth(page, name)).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("group", { name: "たどる深さ" }).locator("[aria-pressed=true]")).toHaveCount(1);
}

function menuLink(page: Page, name: string) {
  return page.getByRole("navigation", { name: "機能" }).getByRole("link", { name, exact: true });
}

test("条件を変えると URL に入り、開き直しても同じ画面と条件が出る", async ({ page, context }) => {
  await page.goto("/#/graph");
  await expectDepth(page, "1 段だけ");

  await depth(page, "3 段まで").click();

  await expectDepth(page, "3 段まで");
  expect(new URL(page.url()).hash).toBe("#/graph?depth=3");

  await page.reload();
  await expectDepth(page, "3 段まで");

  const another = await context.newPage();
  await another.goto(page.url());
  await expectDepth(another, "3 段まで");
  await expect(menuLink(another, "つながり")).toHaveAttribute("aria-current", "page");
});

test("「戻る」で、直前の条件と画面に戻る", async ({ page }) => {
  await page.goto("/#/graph");
  await depth(page, "3 段まで").click();
  await depth(page, "すべて").click();
  await menuLink(page, "変更の確認").click();
  await expect(page.getByRole("heading", { name: "変更の確認", exact: true })).toBeVisible();

  await page.goBack();
  await expectDepth(page, "すべて");

  await page.goBack();
  await expectDepth(page, "3 段まで");

  await page.goBack();
  await expectDepth(page, "1 段だけ");
});

test("ほかの画面へ移ると、前の画面の条件は持ち越さない", async ({ page }) => {
  await page.goto("/#/graph?depth=all");

  await menuLink(page, "変更の確認").click();
  expect(new URL(page.url()).hash).toBe("#/diff");

  await menuLink(page, "つながり").click();
  await expectDepth(page, "1 段だけ");
});

test("条件の付いた URL でも、その画面が出る", async ({ page }) => {
  await page.goto("/#/diff?base=main");

  await expect(page.getByRole("heading", { name: "変更の確認", exact: true })).toBeVisible();
  await expect(menuLink(page, "変更の確認")).toHaveAttribute("aria-current", "page");
});

test("条件の値が壊れていても、知らない名前があっても、画面は初めの値で出る", async ({ page }) => {
  await page.goto("/#/graph?depth=%E0%A4%A&unknown=1");

  await expect(page.getByRole("heading", { name: "atlas" })).toBeVisible();
  await expectDepth(page, "1 段だけ");
});

test("選んでいる深さは、色だけでなく文字の形でも分かる", async ({ page }) => {
  await page.goto("/#/graph?depth=3");

  const style = (name: string) =>
    depth(page, name).evaluate((button) => {
      const { fontWeight, textDecorationLine } = getComputedStyle(button);
      return { fontWeight, textDecorationLine };
    });

  expect(await style("3 段まで")).toEqual({ fontWeight: "700", textDecorationLine: "underline" });
  expect(await style("1 段だけ")).not.toEqual({ fontWeight: "700", textDecorationLine: "underline" });
});

test("選ばれている条件を押し直しても、履歴に積まない", async ({ page }) => {
  await page.goto("/#/diff");
  await menuLink(page, "つながり").click();
  await expectDepth(page, "1 段だけ");

  await depth(page, "1 段だけ").click();

  expect(new URL(page.url()).hash).toBe("#/graph");
  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/diff");
});

test("今いる画面のメニューを押しても、条件を失わない", async ({ page }) => {
  await page.goto("/#/graph?depth=3");

  await menuLink(page, "つながり").click();

  await expectDepth(page, "3 段まで");
  expect(new URL(page.url()).hash).toBe("#/graph?depth=3");
});

test("? が重なった名前は、知らない名前として無視する", async ({ page }) => {
  await page.goto("/#/graph??depth=all");

  await expectDepth(page, "1 段だけ");
});

test("今いる画面のメニューも、修飾キーを押しながらなら新しいタブで開ける", async ({ page, context }) => {
  await page.goto("/#/graph?depth=3");

  const opened = context.waitForEvent("page");
  await menuLink(page, "つながり").click({ modifiers: ["ControlOrMeta"] });
  const tab = await opened;

  await expect(tab.getByRole("heading", { level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?depth=3");
});
