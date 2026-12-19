import { expect, test } from "@playwright/test";

import { button, fileBox, hashParams, pricePath, rectOf, servicePath } from "./file-map-helpers";
import { core, coreFile, openLarge, servicePath as packagePath } from "./large-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";
import {
  allOpen,
  boxIn,
  isApart,
  isInside,
  measure,
  openCoreFile,
  openService,
  press,
  pressToEnd,
  zoomOf,
  zoomText,
} from "./zoom-helpers";

const near = 1;
const twice = 2;
const users = 300;
// ボタンで縮められる端の倍率
const buttonsEnd = 10;
// 初めの 4 つの次の箱
const firstHidden = 4;

test.use({ viewport: { width: 1440, height: 900 } });

test("MAP-15。読めないほど小さい図でも、指すと名前の全部を読める大きさで出し、押して選び直すと 100% に戻る", async ({
  page,
}) => {
  await openCoreFile(page, { open: allOpen });
  const path = "internal/handler/very_long_handler_file_name_150.go";
  await fileBox(page, path).hover();
  const full = fileBox(page, path).locator(".map-full");
  const { height } = await rectOf(full);

  await button(page, "全体を表示").click();
  expect(await zoomOf(page)).toBeLessThan(buttonsEnd);
  await expect(zoomText(page)).not.toHaveText("0%");
  await fileBox(page, path).hover();
  await expect(full).toHaveText(path);
  const tip = await rectOf(full);
  const box = await rectOf(fileBox(page, path));
  expect(tip.height).toBeCloseTo(height, 0);
  expect(Math.abs(tip.x - box.x)).toBeLessThanOrEqual(near);
  expect(Math.abs(tip.y - box.y)).toBeLessThanOrEqual(height);

  await fileBox(page, path).click();
  await expect(fileBox(page, path)).toBeFocused();
  await expect(zoomText(page)).toHaveText("100%");
  expect(isInside(boxIn(await measure(page), path), (await measure(page)).window)).toBe(true);
});

for (const { name, times } of [
  { name: "縮小する", times: twice },
  { name: "拡大する", times: twice },
]) {
  test(`MAP-15。「ほか N」を開いても倍率は変わらず、開いた箱は押した所に出る（${name}）`, async ({ page }) => {
    await openLarge(page, { services: users, params: { package: core } });
    await press(page, name, times);
    const zoom = await zoomText(page).textContent();
    const more = page.locator('[data-fold="left1"]').first();
    await more.focus();
    const before = await rectOf(more);
    await page.keyboard.press("Enter");

    const first = page.locator(`.map-card [data-path="${packagePath(firstHidden)}"]`);
    await expect(first).toBeFocused();
    const after = await rectOf(first);
    expect(Math.abs(after.x - before.x)).toBeLessThanOrEqual(near);
    expect(Math.abs(after.y - before.y)).toBeLessThanOrEqual(near);
    await expect(zoomText(page)).toHaveText(zoom ?? "");
    const measured = await measure(page);
    expect(isInside(boxIn(measured, packagePath(firstHidden)), measured.window)).toBe(true);
  });
}

test("MAP-15。図が替わると 100% に戻り、倍率を URL にも端末にも残さない", async ({ page }) => {
  await openService(page);
  const saved = await page.evaluate(() => Object.keys(localStorage).toSorted());
  const url = page.url();
  await button(page, "拡大する").click();
  expect(page.url()).toBe(url);
  expect(await page.evaluate(() => Object.keys(localStorage).toSorted())).toStrictEqual(saved);
  await page.reload();
  await expect(zoomText(page)).toHaveText("100%");

  await button(page, "拡大する").click();
  await fileBox(page, pricePath).click();
  await expect(fileBox(page, pricePath)).toBeFocused();
  await expect(zoomText(page)).toHaveText("100%");
  const measured = await measure(page);
  expect(isInside(boxIn(measured, pricePath), measured.area)).toBe(true);

  await button(page, "縮小する").click();
  await page.goBack();
  await expect(fileBox(page, servicePath)).toHaveAttribute("aria-pressed", "true");
  await expect(zoomText(page)).toHaveText("100%");

  await button(page, "縮小する").click();
  await button(page, "ディレクトリ").click();
  await expect(zoomText(page)).toHaveText("100%");
});

test("MAP-15。ディレクトリの単位では、前後の図を選び直すと 100% に戻る。すべてを描く図は同じ図なので、倍率を保つ", async ({
  page,
}) => {
  await openLarge(page, { services: users, params: { package: core } });
  await press(page, "縮小する", 1);
  await page
    .locator(`.map-card [data-path="${packagePath(0)}"]`)
    .first()
    .click();
  await expect(page.locator(`.map-card [data-path="${packagePath(0)}"]`)).toHaveAttribute("aria-pressed", "true");
  await expect(zoomText(page)).toHaveText("100%");

  await page.getByRole("button", { name: "パッケージの一覧に戻る" }).click();
  await expect(page.getByRole("group", { name: "パッケージの一覧" })).toBeVisible();
  await expect(zoomText(page)).toHaveCount(0);

  await page.unrouteAll();
  await answer(page);
  await answerPackages(page);
  await page.goto("/#/graph?project=shop-api&package=shop-api%2Finternal%2Forder");
  await page.reload();
  const model = page.locator('.map-card [data-path="shop-api/internal/model"]');
  await expect(model).toBeVisible();
  await press(page, "縮小する", twice);
  const before = await rectOf(model);
  await model.click();
  await expect(model).toHaveAttribute("aria-pressed", "true");
  await expect(zoomText(page)).toHaveText("50%");
  expect(await rectOf(model)).toStrictEqual(before);
  expect(hashParams(page).package).toBe("shop-api/internal/model");

  await page.evaluate(() => {
    globalThis.location.hash = globalThis.location.hash.replace("project=shop-api", "project=market-api");
  });
  await expect(zoomText(page)).toHaveText("100%");
});

for (const zoomed of [false, true]) {
  test(`MAP-15。Tab で移った箱は、図の欄と画面の中に見え、倍率の部品に隠れない（${zoomed ? "200%" : "100%"}）`, async ({
    page,
  }) => {
    await openCoreFile(page, { open: "left1-20" });
    if (zoomed) {
      await pressToEnd(page, "拡大する");
    }
    await page.locator(".map-canvas button").first().focus();
    const total = await page.locator(".map-canvas button").count();
    for (let i = 1; i < total; i += 1) {
      // oxlint-disable-next-line no-await-in-loop
      await page.keyboard.press("Tab");
      // oxlint-disable-next-line no-await-in-loop
      const seen = await page.evaluate(() => {
        const box = document.activeElement?.getBoundingClientRect();
        const controls = document.querySelector(".map-zoom")?.getBoundingClientRect();
        return { box, controls };
      });
      // oxlint-disable-next-line no-await-in-loop
      const { area, window } = await measure(page);
      if (seen.box === undefined || seen.controls === undefined) {
        throw new Error("not drawn");
      }
      expect(isInside(seen.box, { ...window, left: area.left, right: area.right })).toBe(true);
      expect(isApart(seen.box, seen.controls)).toBe(true);
    }
    const { scrollY } = await measure(page);
    await page.keyboard.press("Tab");
    await expect(button(page, "縮小する")).toBeFocused();
    expect((await measure(page)).scrollY).toBe(scrollY);
  });
}

test("MAP-15。選び直した箱が、画面の下に留めた倍率の部品に重なる所に来るときは、離れた所に見せる", async ({ page }) => {
  const path = "internal/handler/very_long_handler_file_name_000.go";
  const viewport = { width: 1440, height: 900 };
  await openCoreFile(page);
  await fileBox(page, path).click();
  // 押しただけで前の図の箱にフォーカスが付くので、選んだ図が描かれるまで待つ
  await expect(fileBox(page, path)).toHaveAttribute("aria-pressed", "true");
  const { bottom } = boxIn(await measure(page), path);

  await page.goBack();
  await expect(fileBox(page, coreFile)).toBeVisible();
  await page.setViewportSize({ ...viewport, height: Math.ceil(bottom) + twice });
  // 押す前に画面が送られないよう、マウスを使わない
  await fileBox(page, path).dispatchEvent("click");
  await expect(fileBox(page, path)).toBeFocused();

  const measured = await measure(page);
  expect(isInside(boxIn(measured, path), measured.window)).toBe(true);
  expect(isApart(boxIn(measured, path), measured.controls)).toBe(true);
});
