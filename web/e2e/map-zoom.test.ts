import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { button, fileBox, pricePath, servicePath } from "./file-map-helpers";
import { core, openLarge } from "./large-server";
import {
  allOpen,
  boxIn,
  centerOf,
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

const boxWidth = 136;
const near = 1;
const whole = 100;
const largest = 2;
const users = 300;
const notch = 120;
// 100% から 199.8% になる、ホイールの動き
// oxlint-disable-next-line no-magic-numbers
const almostLargest = [-25, -25, -19.2];

test.use({ viewport: { width: 1440, height: 900 } });

async function widthOf(page: Page, path: string) {
  const { left, right } = boxIn(await measure(page), path);
  return right - left;
}

test("MAP-15。ボタンで拡大と縮小ができ、倍率が支援技術に伝わり、見えている所の真ん中が動かない", async ({ page }) => {
  await openService(page);
  await expect(page.getByRole("group", { name: "図の大きさ" })).toBeVisible();
  await expect(zoomText(page)).toHaveText("100%");
  const before = await measure(page);

  await button(page, "拡大する").click();
  await expect(zoomText(page)).toHaveText("125%");
  const after = await measure(page);
  const center = centerOf(before.area);
  const ratio = 1.25;
  expect(await widthOf(page, servicePath)).toBeCloseTo(boxWidth * ratio, 0);
  for (const axis of ["x", "y"] as const) {
    const was = centerOf(boxIn(before, servicePath))[axis] - center[axis];
    expect(Math.abs(centerOf(boxIn(after, servicePath))[axis] - center[axis] - was * ratio)).toBeLessThanOrEqual(near);
  }

  await button(page, "縮小する").click();
  await button(page, "縮小する").click();
  await expect(zoomText(page)).toHaveText("75%");
});

test("MAP-15。100% で画面に収まる図では、続けて押しても、ボタンと画面が動かない", async ({ page }) => {
  await openService(page);
  const { controls, scrollY } = await measure(page);

  for (const name of ["拡大する", "拡大する", "拡大する", "縮小する", "縮小する", "縮小する", "縮小する", "縮小する"]) {
    // oxlint-disable-next-line no-await-in-loop
    await button(page, name).click();
    // oxlint-disable-next-line no-await-in-loop
    const now = await measure(page);
    expect(Math.abs(now.controls.top - controls.top)).toBeLessThanOrEqual(near);
    expect(now.scrollY).toBe(scrollY);
  }
});

test("MAP-15。倍率は 10% から 200% までで、端ではボタンが効かないことを伝え、フォーカスは残る", async ({ page }) => {
  await openService(page);

  await pressToEnd(page, "拡大する");
  await expect(zoomText(page)).toHaveText("200%");
  await expect(button(page, "拡大する")).toHaveAttribute("aria-disabled", "true");
  await expect(button(page, "拡大する")).toBeFocused();
  expect(await widthOf(page, servicePath)).toBeCloseTo(boxWidth * largest, 0);

  await pressToEnd(page, "縮小する");
  await expect(zoomText(page)).toHaveText("10%");
  await expect(button(page, "縮小する")).toHaveAttribute("aria-disabled", "true");
  await expect(button(page, "拡大する")).toHaveAttribute("aria-disabled", "false");
});

test("MAP-15。ホイールで 200% と出る所まで拡大したら、「拡大する」が効かないことを伝える", async ({ page }) => {
  await openService(page);
  const { x, y } = centerOf(boxIn(await measure(page), servicePath));
  await page.mouse.move(x, y);

  await page.keyboard.down("Control");
  for (const turn of almostLargest) {
    // oxlint-disable-next-line no-await-in-loop
    await page.mouse.wheel(0, turn);
  }
  await page.keyboard.up("Control");

  await expect(zoomText(page)).toHaveText("200%");
  await expect(button(page, "拡大する")).toHaveAttribute("aria-disabled", "true");
});

test("MAP-15。箱にいても、+ と - で拡大と縮小、0 で全体を表示できる。Ctrl や Cmd と合わせたキーは、ブラウザに残す", async ({
  page,
}) => {
  await openService(page);
  await fileBox(page, servicePath).focus();
  await page.keyboard.press("+");
  await page.keyboard.press("+");
  await expect(zoomText(page)).toHaveText("150%");
  await page.keyboard.press("-");
  await expect(zoomText(page)).toHaveText("125%");
  await page.keyboard.press("0");
  await expect(zoomText(page)).toHaveText("100%");
  await expect(fileBox(page, servicePath)).toBeFocused();

  const keys = ["ctrlKey", "metaKey", "altKey"].flatMap((modifier) =>
    ["+", "=", "-", "0", "ArrowLeft"].map((key) => ({ key, [modifier]: true })),
  );
  const taken = await fileBox(page, servicePath).evaluate(
    (box, pressed) =>
      pressed.filter(
        (init) => !box.dispatchEvent(new KeyboardEvent("keydown", { ...init, bubbles: true, cancelable: true })),
      ),
    keys,
  );
  expect(taken).toStrictEqual([]);
  await expect(zoomText(page)).toHaveText("100%");
});

test("MAP-15。Ctrl とホイールでは、指した所を中心に拡大と縮小をする", async ({ page }) => {
  await openService(page);
  const before = centerOf(boxIn(await measure(page), pricePath));
  await page.mouse.move(before.x, before.y);
  await page.keyboard.down("Control");
  await page.mouse.wheel(0, -notch);
  await page.mouse.wheel(0, -notch);
  await expect.poll(async () => await zoomOf(page)).toBeGreaterThan(whole);
  const near2 = centerOf(boxIn(await measure(page), pricePath));
  expect(Math.abs(near2.x - before.x)).toBeLessThanOrEqual(near + 1);
  expect(Math.abs(near2.y - before.y)).toBeLessThanOrEqual(near + 1);

  await page.mouse.wheel(0, notch);
  await page.mouse.wheel(0, notch);
  await page.mouse.wheel(0, notch);
  await page.keyboard.up("Control");
  await expect.poll(async () => await zoomOf(page)).toBeLessThan(whole);
});

test("MAP-15。画面より長い図でも、途中まで送ってから拡大と縮小をすると、見えている所の真ん中が動かない", async ({
  page,
}) => {
  await openCoreFile(page, { open: "left1-40" });
  await page.evaluate(() => globalThis.scrollBy(0, globalThis.innerHeight));
  const before = await measure(page);
  const middle = before.window.bottom / largest;
  const path = Object.values(before.boxes).find(({ top }) => top > middle)?.path ?? "";
  const was = boxIn(before, path).top - middle;

  for (const { name, ratio } of [
    { name: "拡大する", ratio: 1.25 },
    { name: "縮小する", ratio: 1 },
    { name: "縮小する", ratio: 0.75 },
  ]) {
    // oxlint-disable-next-line no-await-in-loop
    await press(page, name);
    // oxlint-disable-next-line no-await-in-loop
    const now = boxIn(await measure(page), path).top - middle;
    expect(Math.abs(now - was * ratio)).toBeLessThanOrEqual(near + near);
  }
});

test("MAP-15。ふつうのホイールは倍率を変えずに画面を送る。拡大して欄の中で送れる図でも、端から先は画面を送る", async ({
  page,
}) => {
  await openCoreFile(page, { open: "left1-20" });
  const { area } = await measure(page);
  await page.mouse.move(area.left + notch, area.top + notch);
  await page.mouse.wheel(0, notch);
  await expect.poll(async () => (await measure(page)).scrollY).toBeGreaterThan(0);
  await expect(zoomText(page)).toHaveText("100%");

  await page.setViewportSize({ width: 1440, height: 700 });
  await openService(page);
  await page.reload();
  await expect(fileBox(page, servicePath)).toBeVisible();
  await pressToEnd(page, "拡大する");
  const { x, y } = centerOf((await measure(page)).area);
  await page.mouse.move(x, y);
  await expect
    .poll(async () => {
      await page.mouse.wheel(0, notch);
      return (await measure(page)).scrollY;
    })
    .toBeGreaterThan(0);
});

for (const { name, open } of [
  { name: "ファイルの単位", open: async (page: Page) => await openCoreFile(page, { open: "left1-40" }) },
  { name: "すべて開いた、300 を超える箱", open: async (page: Page) => await openCoreFile(page, { open: allOpen }) },
  {
    name: "ディレクトリの単位の前後の図",
    open: async (page: Page) => await openLarge(page, { services: users, params: { package: core, open: "left1-40" } }),
  },
  {
    name: "ディレクトリの単位のすべてを描く図",
    open: async (page: Page) => await openLarge(page, { services: 5, lone: 1, params: { package: core } }),
  },
]) {
  test(`MAP-15。途中まで送って拡大していても、「全体を表示」の 1 回で、図の全体が縦も横も画面に入る（${name}）`, async ({
    page,
  }) => {
    await open(page);
    await expect(page.locator(".map-canvas")).toBeVisible();
    await press(page, "拡大する", 1);
    await page.evaluate(() => globalThis.scrollBy(0, globalThis.innerHeight));

    await button(page, "全体を表示").click();

    const { canvas, area, window, controls } = await measure(page);
    expect(isInside(canvas, area)).toBe(true);
    expect(isInside(canvas, window)).toBe(true);
    expect(isInside(controls, window)).toBe(true);
    expect(isApart(canvas, controls)).toBe(true);
    expect(await zoomOf(page)).toBeLessThan(whole);
    expect(await zoomOf(page)).toBeGreaterThan(0);
  });
}

test("MAP-15。100% で収まる図では、「全体を表示」で 100% に戻し、拡大してまでは合わせない", async ({ page }) => {
  await openService(page);
  const before = await measure(page);
  for (const name of ["拡大する", "縮小する"]) {
    // oxlint-disable-next-line no-await-in-loop
    await pressToEnd(page, name);
    // oxlint-disable-next-line no-await-in-loop
    await button(page, "全体を表示").click();
    // oxlint-disable-next-line no-await-in-loop
    const { canvas, area, controls } = await measure(page);
    expect(isInside(canvas, area)).toBe(true);
    expect(controls).toStrictEqual(before.controls);
    // oxlint-disable-next-line no-await-in-loop
    await expect(zoomText(page)).toHaveText("100%");
  }
  // 横がわずかに入りきらず、100% より少しだけ縮めたときも、押せば見た目が変わる
  await press(page, "拡大する");
  await expect(zoomText(page)).toHaveText("125%");
});
