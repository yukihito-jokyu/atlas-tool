import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { button, fileBox, hashParams, openFile, servicePath } from "./file-map-helpers";
import { core, openLarge } from "./large-server";
import { boxIn, centerOf, measure, press } from "./zoom-helpers";
import type { Measured } from "./zoom-helpers";

const handlerPath = "internal/handler/order.go";
const near = 1;
const by = { x: 70, y: 50 };
const jitter = 2;
const zoomPresses = 3;
const far = 500;
const many = 3000;
// core と、「たたむ」でない 4 つずつの flow と dep
const manyBoxes = 3009;

test.use({ viewport: { width: 1440, height: 900 } });

type Point = { x: number; y: number };

async function grab(page: Page, from: Point, move = by) {
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x - move.x, from.y - move.y, { steps: 5 });
}

// 拡大して、縦にも横にも送れるようにする
async function openZoomed(page: Page) {
  await openFile(page, servicePath);
  await expect(fileBox(page, servicePath)).toBeVisible();
  await press(page, "拡大する", zoomPresses);
  return await measure(page);
}

async function movedFrom(page: Page, before: Measured) {
  const { canvas } = await measure(page);
  return { x: before.canvas.left - canvas.left, y: before.canvas.top - canvas.top };
}

async function expectMoved(page: Page, before: Measured, expected: Point) {
  const moved = await movedFrom(page, before);
  expect(Math.abs(moved.x - expected.x)).toBeLessThanOrEqual(near);
  expect(Math.abs(moved.y - expected.y)).toBeLessThanOrEqual(near);
}

for (const { name, from } of [
  { name: "箱の上", from: (m: Measured) => centerOf(boxIn(m, servicePath)) },
  {
    name: "箱のない所",
    from: (m: Measured) => ({ x: m.area.left + by.x + by.x, y: m.area.top + by.y + by.y }),
  },
]) {
  test(`MAP-15。${name}をつかんで動かすと、図が動かした分だけ動き、箱を選ばない。その後は、押すと選べる`, async ({
    page,
  }) => {
    const before = await openZoomed(page);
    const point = from(before);

    await grab(page, point);
    await expectMoved(page, before, by);
    await page.mouse.up();
    await page.mouse.move(point.x, point.y);
    await expectMoved(page, before, by);
    expect(hashParams(page).file).toBe(servicePath);

    await fileBox(page, handlerPath).click();
    await expect.poll(() => hashParams(page).file).toBe(handlerPath);
  });
}

test("MAP-15。選んでいない箱をつかんで動かしても、その箱を選ばない。動かした後に、キーでは選べる", async ({ page }) => {
  const before = await openZoomed(page);
  await grab(page, centerOf(boxIn(before, handlerPath)), { x: -by.x, y: by.y });
  await page.mouse.up();
  expect((await movedFrom(page, before)).x).toBeLessThan(0);
  expect(hashParams(page).file).toBe(servicePath);

  await fileBox(page, handlerPath).focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).file).toBe(handlerPath);
});

test("MAP-15。押したときの小さなぶれは、動かしたことにせず、箱を選ぶ", async ({ page }) => {
  const before = await openZoomed(page);
  await grab(page, centerOf(boxIn(before, handlerPath)), { x: jitter, y: jitter });
  await page.mouse.up();

  await expect.poll(() => hashParams(page).file).toBe(handlerPath);
});

test("MAP-15。画面より長い図は、「ほか N」の上からでも縦に動かせ、開かない", async ({ page }) => {
  await openLarge(page, { services: 300, params: { package: core, open: "left1-20" } });
  const more = page.locator('[data-fold="left1"]').first();
  await more.scrollIntoViewIfNeeded();
  const before = await measure(page);
  const rect = await more.boundingBox();
  await grab(page, { x: (rect?.x ?? 0) + by.x, y: (rect?.y ?? 0) + 1 }, { x: 0, y: -by.y });
  await page.mouse.up();

  await expectMoved(page, before, { x: 0, y: -by.y });
  expect(hashParams(page).open).toBe("left1-20");
  await more.click();
  await expect.poll(() => hashParams(page).open).toBe("left1-40");
});

test("MAP-15。途中で取り消されるか、動きを受け取れなくなるか、左のボタンだけを離したら、そこで止まり、箱も選ばない", async ({
  page,
}) => {
  for (const stop of ["pointercancel", "release", "pointermove"]) {
    // oxlint-disable-next-line no-await-in-loop
    const before = await openZoomed(page);
    const point = centerOf(boxIn(before, handlerPath));
    const away = { x: -by.x, y: by.y };
    // oxlint-disable-next-line no-await-in-loop
    await grab(page, point, away);
    // oxlint-disable-next-line no-await-in-loop
    await page.locator(".map-scroll").evaluate((area, how) => {
      if (how === "release") {
        area.releasePointerCapture(1);
      } else {
        // 左のボタンを離したことは、ほかのボタンを押していると、buttons の変わった動きで届く
        area.dispatchEvent(new PointerEvent(how, { pointerId: 1, isPrimary: true, bubbles: true, buttons: 2 }));
      }
    }, stop);
    // oxlint-disable-next-line no-await-in-loop
    const stopped = await movedFrom(page, before);
    // oxlint-disable-next-line no-await-in-loop
    await page.mouse.move(point.x, point.y);
    // oxlint-disable-next-line no-await-in-loop
    await page.mouse.up();

    // oxlint-disable-next-line no-await-in-loop
    await expectMoved(page, before, stopped);
    expect(hashParams(page).file).toBe(servicePath);
    // oxlint-disable-next-line no-await-in-loop
    await page.reload();
  }
});

test("MAP-15。左のボタンを離したら、右のボタンを押していても、そこで終わる", async ({ page }) => {
  const before = await openZoomed(page);
  const point = centerOf(boxIn(before, servicePath));
  await grab(page, point);
  await page.mouse.down({ button: "right" });
  await page.mouse.up({ button: "left" });
  await page.mouse.move(point.x, point.y);
  await page.mouse.up({ button: "right" });

  await expectMoved(page, before, by);
});

test("MAP-15。窓の外で離しても、そこで終わり、その後はキーで箱を選べる", async ({ page }) => {
  const before = await openZoomed(page);
  await grab(page, centerOf(boxIn(before, servicePath)), { x: far, y: far + far });
  await page.mouse.up();
  const stopped = await movedFrom(page, before);
  await page.mouse.move(before.area.left + by.x, before.area.top + by.y);
  await expectMoved(page, before, stopped);

  await fileBox(page, handlerPath).focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).file).toBe(handlerPath);
});

test("MAP-15。図の端で押して、動かす前に外へ出て離したら、外で押し直して戻っても動かない", async ({ page }) => {
  const before = await openZoomed(page);
  const { right, top } = before.area;
  const y = top + by.y;
  await page.mouse.move(right - jitter, y);
  await page.mouse.down();
  await page.mouse.move(right + by.y / jitter / jitter, y);
  await page.mouse.up();

  await page.mouse.down();
  await page.mouse.move(right - by.x, y + by.y, { steps: 5 });
  await expectMoved(page, before, { x: 0, y: 0 });
  await page.mouse.up();
});

test("MAP-15。つかんで動かした後の click が届かなくても、キーで箱を選べる", async ({ page }) => {
  const before = await openZoomed(page);
  await grab(page, centerOf(boxIn(before, servicePath)));
  await fileBox(page, handlerPath).focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).file).toBe(handlerPath);
});

test("MAP-15。右のボタンでは動かさない", async ({ page }) => {
  const before = await openZoomed(page);
  const point = centerOf(boxIn(before, servicePath));
  await page.mouse.move(point.x, point.y);
  await page.mouse.down({ button: "right" });
  await page.mouse.move(point.x - by.x, point.y - by.y);
  await page.mouse.up({ button: "right" });

  await expectMoved(page, before, { x: 0, y: 0 });
});

for (const { name, focus } of [
  { name: "箱", focus: (page: Page) => fileBox(page, servicePath) },
  { name: "「拡大する」", focus: (page: Page) => button(page, "拡大する") },
]) {
  test(`MAP-15。${name}にいるとき、矢印で縦にも横にも動かせる`, async ({ page }) => {
    await openZoomed(page);
    await focus(page).focus();
    const before = await measure(page);
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("ArrowDown");
    await expect.poll(async () => (await movedFrom(page, before)).x).toBeGreaterThan(by.y);
    await expect.poll(async () => (await movedFrom(page, before)).y).toBeGreaterThan(by.y);

    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowUp");
    await expect.poll(async () => await movedFrom(page, before)).toStrictEqual({ x: 0, y: 0 });
  });
}

test("NFR-01。3,000 を超える箱の図でも、動かしている間と倍率を変えたときに、箱と線を描き直さない", async ({
  page,
}, testInfo) => {
  await openLarge(page, { services: many, params: { package: core, open: "left1-4000" } });
  await expect(page.locator(".map-canvas .map-box")).toHaveCount(manyBoxes);
  await page.evaluate(() => {
    const seen = { changed: 0, gaps: [] as number[] };
    Object.assign(globalThis, { seen });
    const canvas = document.querySelector(".map-canvas");
    if (canvas !== null) {
      new MutationObserver((records) => {
        seen.changed += records.filter(({ target }) => target !== canvas).length;
      }).observe(canvas, { subtree: true, childList: true, attributes: true });
    }
    let previous = performance.now();
    const frame = (now: number) => {
      seen.gaps.push(Math.round(now - previous));
      previous = now;
      requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  });
  const { area } = await measure(page);
  const from = { x: area.left + by.x, y: area.top + far };
  await grab(page, from, { x: 0, y: far });
  await page.mouse.up();
  expect((await measure(page)).scrollY).toBeGreaterThan(by.y);
  await button(page, "縮小する").click();
  await button(page, "全体を表示").click();

  const seen = await page.evaluate(() => (globalThis as unknown as { seen: { changed: number; gaps: number[] } }).seen);
  testInfo.annotations.push({ type: "pan", description: JSON.stringify(seen) });
  // 時間は機械の負荷で変わるので、重くなる元の、描き直した数で見る
  expect(seen.changed).toBe(0);
});
