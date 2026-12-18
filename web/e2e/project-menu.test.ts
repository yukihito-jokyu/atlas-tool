import { expect, test } from "@playwright/test";

import { answer, defaultProjects, isFocused, menu, moreButton, serverError } from "./project-server";

// 真ん中を求めるときに割る数
const halves = 2;

test("「…」を押すと、もう一度解析する、プロジェクトの設定、一覧から外すが出る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  const button = moreButton(page, "shop-api");
  await expect(button).toHaveAttribute("aria-haspopup", "menu");
  await expect(button).toHaveAttribute("aria-expanded", "false");
  await button.click();

  await expect(button).toHaveAttribute("aria-expanded", "true");
  await expect(menu(page, "shop-api").getByRole("menuitem")).toHaveText([
    "もう一度解析する",
    "プロジェクトの設定",
    "一覧から外すリポジトリのフォルダは消えません",
  ]);
  // メニューの中の項目を、一覧の行として数えない
  await expect(page.getByRole("list", { name: "プロジェクト" }).getByRole("listitem")).toHaveCount(
    defaultProjects.length,
  );

  const width = await menu(page, "shop-api").evaluate((element) => getComputedStyle(element).width);
  expect(width).toBe("300px");

  await page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 }).click();
  await expect(menu(page, "shop-api")).toHaveCount(0);
  await expect(button).toHaveAttribute("aria-expanded", "false");
});

test("URL のプロジェクトでは、外しても GitHub のリポジトリは消えないと書く", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "mail-worker").click();
  await expect(menu(page, "mail-worker").getByRole("menuitem", { name: /一覧から外す/u })).toContainText(
    "GitHub のリポジトリは消えません",
  );
});

test("最後の行のメニューも、一覧の枠に切られずに押せる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "new-api").click();
  const last = menu(page, "new-api").getByRole("menuitem", { name: /一覧から外す/u });
  await expect(last).toBeInViewport();
  // 枠に切られていれば、項目の真ん中には、下にある別の要素が出る。スクロールすると枠の中が動くので、しない
  const topmost = await last.evaluate((element, half) => {
    const box = element.getBoundingClientRect();
    const hit = document.elementFromPoint(box.x + box.width / half, box.y + box.height / half);
    return hit !== null && element.contains(hit);
  }, halves);
  expect(topmost).toBe(true);
});

test("キーボードで開き、矢印と Tab で選び、Esc で閉じて「…」へ戻る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");
  const button = moreButton(page, "shop-api");

  await button.focus();
  await page.keyboard.press("Enter");
  expect(await isFocused(page, "もう一度解析する")).toBe(true);

  await page.keyboard.press("ArrowDown");
  expect(await isFocused(page, "プロジェクトの設定")).toBe(true);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  expect(await isFocused(page, "もう一度解析する")).toBe(true);
  await page.keyboard.press("ArrowUp");
  expect(await isFocused(page, "一覧から外す")).toBe(true);
  await page.keyboard.press("Home");
  expect(await isFocused(page, "もう一度解析する")).toBe(true);
  await page.keyboard.press("End");
  expect(await isFocused(page, "一覧から外す")).toBe(true);

  await page.keyboard.press("Shift+Tab");
  expect(await isFocused(page, "プロジェクトの設定")).toBe(true);
  await page.keyboard.press("Tab");
  expect(await isFocused(page, "一覧から外す")).toBe(true);

  await page.keyboard.press("Escape");
  await expect(menu(page, "shop-api")).toHaveCount(0);
  await expect(button).toBeFocused();
  const ring = await button.evaluate((element) => getComputedStyle(element).outlineStyle);
  expect(ring).toBe("solid");

  await page.keyboard.press("ArrowUp");
  expect(await isFocused(page, "一覧から外す")).toBe(true);
  await page.keyboard.press("Escape");
  await page.keyboard.press("Space");
  expect(await isFocused(page, "もう一度解析する")).toBe(true);
});

test("メニューの外へ Tab で出ると、メニューが閉じる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("End");
  await page.keyboard.press("Tab");

  await expect(menu(page, "shop-api")).toHaveCount(0);
  await expect(moreButton(page, "shop-api")).toHaveAttribute("aria-expanded", "false");
});

test("もう一度解析するを選ぶと、解析を始めて「解析しています」へ移る", async ({ page }) => {
  const server = await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api").getByRole("menuitem", { name: "もう一度解析する" }).click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyzing?project=shop-api");
  expect(server.posts).toStrictEqual(["shop-api"]);
});

test("もう一度解析するで始められなければ、理由を文で出し、一覧に残る", async ({ page }) => {
  await answer(page);
  await page.route("/api/projects/shop-api/analysis", (route) => route.fulfill({ status: serverError }));
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api").getByRole("menuitem", { name: "もう一度解析する" }).click();

  await expect(page.getByRole("alert")).toHaveText("shop-api の解析を始められませんでした");
  expect(new URL(page.url()).hash).toBe("#/projects");
});

test("プロジェクトの設定を選ぶと、そのプロジェクトの設定の画面へ移る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "new-api").click();
  await menu(page, "new-api").getByRole("menuitem", { name: "プロジェクトの設定" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクトの設定", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/project-settings?project=new-api");
});

test("最初の項目から Shift+Tab で「…」へ戻ると閉じ、開いているときに「…」を押しても閉じる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");
  const button = moreButton(page, "shop-api");

  await button.focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Shift+Tab");
  await expect(menu(page, "shop-api")).toHaveCount(0);
  await expect(button).toBeFocused();
  await expect(button).toHaveAttribute("aria-expanded", "false");

  await button.click();
  await expect(menu(page, "shop-api")).toBeVisible();
  await button.click();
  await expect(menu(page, "shop-api")).toHaveCount(0);
  await expect(button).toBeFocused();
});
