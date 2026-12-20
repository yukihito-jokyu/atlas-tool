import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { hashParams } from "./file-map-helpers";
import { answerAll, chooseDepth, chosen, depthButton, functionHash, unitButton } from "./function-map-helpers";
import { calcTotal } from "./function-server";

const opened = { project: "shop-api", unit: "function", ...chosen(calcTotal) };

// 画面の条件の代わりに、関数の図の深さ（FUN-03）を変える
async function openFunction(page: Page, more: Record<string, string> = {}) {
  await answerAll(page);
  await page.goto(functionHash({ ...opened, ...more }));
  await expect(depthButton(page)).toBeVisible();
}

function menuLink(page: Page, name: string) {
  return page.getByRole("navigation", { name: "機能" }).getByRole("link", { name, exact: true });
}

test("条件を変えると URL に入り、開き直しても同じ画面と条件が出る", async ({ page, context }) => {
  await openFunction(page);
  await expect(depthButton(page)).toHaveText("3 段まで");

  await chooseDepth(page, "1 段だけ");

  await expect(depthButton(page)).toHaveText("1 段だけ");
  expect(hashParams(page)).toStrictEqual({ ...opened, depth: "1" });

  await page.reload();
  await expect(depthButton(page)).toHaveText("1 段だけ");

  const another = await context.newPage();
  await answerAll(another);
  await another.goto(page.url());
  await expect(depthButton(another)).toHaveText("1 段だけ");
  await expect(menuLink(another, "つながり")).toHaveAttribute("aria-current", "page");
});

test("「戻る」で、直前の条件と画面に戻る", async ({ page }) => {
  await openFunction(page);
  await chooseDepth(page, "1 段だけ");
  await chooseDepth(page, "すべて");
  await menuLink(page, "変更の確認").click();
  await expect(page.getByRole("heading", { name: "変更の確認", exact: true })).toBeVisible();

  await page.goBack();
  await expect(depthButton(page)).toHaveText("すべて");

  await page.goBack();
  await expect(depthButton(page)).toHaveText("1 段だけ");

  await page.goBack();
  await expect(depthButton(page)).toHaveText("3 段まで");
});

test("ほかの画面へ移ると、プロジェクトだけを引き継ぎ、前の画面の条件は持ち越さない", async ({ page }) => {
  await openFunction(page, { depth: "all" });

  await menuLink(page, "変更の確認").click();
  expect(new URL(page.url()).hash).toBe("#/diff?project=shop-api");

  await menuLink(page, "つながり").click();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");
});

test("条件の付いた URL でも、その画面が出る", async ({ page }) => {
  await page.goto("/#/diff?base=main");

  await expect(page.getByRole("heading", { name: "変更の確認", exact: true })).toBeVisible();
  await expect(menuLink(page, "変更の確認")).toHaveAttribute("aria-current", "page");
});

test("条件の値が壊れていても、知らない名前があっても、画面は初めの値で出る", async ({ page }) => {
  await answerAll(page);
  await page.goto(`${functionHash()}&depth=%E0%A4%A&unknown=1`);

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await expect(depthButton(page)).toHaveText("3 段まで");
});

test("選んでいる単位は、色だけでなく文字の形でも分かる", async ({ page }) => {
  await openFunction(page);

  await expect(unitButton(page, "関数")).toHaveCSS("text-decoration-line", "underline");
  await expect(unitButton(page, "ファイル")).toHaveCSS("text-decoration-line", "none");
});

test("選ばれている条件を押し直しても、履歴に積まない", async ({ page }) => {
  await answerAll(page);
  await page.goto("/#/diff");
  await page.goto(functionHash(chosen(calcTotal)));

  await chooseDepth(page, "3 段まで");

  expect(hashParams(page)).toStrictEqual(opened);
  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/diff");
});

test("今いる画面のメニューを押しても、条件を失わない", async ({ page }) => {
  await openFunction(page, { depth: "all" });

  await menuLink(page, "つながり").click();

  await expect(depthButton(page)).toHaveText("すべて");
  expect(hashParams(page)).toStrictEqual({ ...opened, depth: "all" });
});

test("? が重なった名前は、知らない名前として無視する", async ({ page }) => {
  await answerAll(page);
  await page.goto("/#/graph??unit=function&project=shop-api");

  await expect(unitButton(page, "ディレクトリ")).toHaveAttribute("aria-pressed", "true");
});

test("今いる画面のメニューも、修飾キーを押しながらなら新しいタブで開ける", async ({ page, context }) => {
  await openFunction(page, { depth: "all" });

  const waiting = context.waitForEvent("page");
  await menuLink(page, "つながり").click({ modifiers: ["ControlOrMeta"] });
  const tab = await waiting;

  await expect(menuLink(tab, "つながり")).toHaveAttribute("aria-current", "page");
  expect(new URL(tab.url()).hash).toBe("#/graph?project=shop-api");
  expect(hashParams(page)).toStrictEqual({ ...opened, depth: "all" });
});
