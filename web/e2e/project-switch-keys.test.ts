import { expect, test } from "@playwright/test";

import { answer, focusedText, switchButton, switchMenu } from "./switch-server";

// 余分に読むなら、移った直後に頼むので、これだけ待てば数に入る
const settle = 500;

test("「検索の候補」からプロジェクトを選んでも、一覧は 1 回だけ読み直す", async ({ page }) => {
  await answer(page);
  let reads = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/projects" && request.method() === "GET") {
      reads += 1;
    }
  });
  await page.goto("/#/search");
  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem", { name: /market-api/u })).toBeVisible();
  const first = reads;

  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();

  await expect(switchButton(page)).toHaveText("market-apiGo 1.22");
  await page.waitForTimeout(settle);
  expect(reads).toBe(first + 1);
});

test("最初の項目から Shift+Tab でボタンへ戻ると閉じ、開いているときにボタンを押しても閉じる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  // 一覧を読み終える前に開くと、最初の項目はまだ無いプロジェクトでなく「プロジェクトの一覧」になる
  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Shift+Tab");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
  await expect(button).toHaveAttribute("aria-expanded", "false");

  await button.click();
  await expect(switchMenu(page)).toBeVisible();
  await button.click();
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("メニューを開いたまま履歴を戻ると、メニューが閉じてボタンにフォーカスが残る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await expect(switchButton(page)).toHaveText("market-apiGo 1.22");

  await switchButton(page).focus();
  await page.keyboard.press("Enter");
  await page.goBack();

  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(switchButton(page)).toBeFocused();
});

test("今のプロジェクトを Enter で選ぶと、閉じてボタンへ戻る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  // 一覧を読み終える前に開くと、最初の項目はまだ無いプロジェクトでなく「プロジェクトの一覧」になる
  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("Enter");
  expect(await focusedText(page)).toMatch(/^shop-api/u);
  await page.keyboard.press("Enter");

  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("今の画面と同じ所を Enter で選ぶと、閉じてボタンへ戻る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  // 一覧を読み終える前に開くと、最初の項目はまだ無いプロジェクトでなく「プロジェクトの一覧」になる
  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("ArrowUp");
  expect(await focusedText(page)).toBe("プロジェクトの設定");
  await page.keyboard.press("Enter");

  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});
