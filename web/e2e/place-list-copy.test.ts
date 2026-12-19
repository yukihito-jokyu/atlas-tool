// FUN-05、NAV-05。「直したら見る場所」の一覧を写すことと、その通知
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { openFile, pricePath, rectOf } from "./file-map-helpers";
import { functionBox, openMade } from "./function-map-helpers";
import { functionMapOf, functionOf, placeOrder } from "./function-server";
import { openSampleTree } from "./function-tree-helpers";
import { placeCount, placeList, placeRows, placesOf } from "./place-list-helpers";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const before = "押す前から入っていた文";
const callers = 4000;
const manyLines = 140_000;
// 時計を止める時刻。画面が出た後なら、いつでもよい
const pausedAtMs = 60_000;
const shownMs = 3000;

function copyButton(page: Page) {
  return placeList(page).getByRole("button", { name: "一覧を写す", exact: true });
}

function toast(page: Page) {
  return page.getByRole("status").filter({ hasText: "写しました" });
}

function failure(page: Page) {
  return placeList(page).getByRole("alert");
}

async function readCopied(page: Page) {
  return await page.evaluate(async () => await navigator.clipboard.readText());
}

// 同じブラウザで前に流れたテストの写した文が残っているので、別の文に替えてから押す
async function copy(page: Page) {
  await page.evaluate(async (text) => {
    await navigator.clipboard.writeText(text);
  }, before);
  await copyButton(page).click();
  await expect(toast(page)).toBeVisible();
  return await readCopied(page);
}

const nearPlaces = [
  "- Service.PlaceOrder · internal/order/service.go:23 · 直接",
  "- Quote · internal/order/quote.go:41 · 直接",
];
const farPlaces = [
  "- OrderHandler.Create · internal/handler/order.go:20 · 2 段先",
  "- QuoteHandler.Get · internal/handler/quote.go:22 · 2 段先",
  "- RegisterRoutes · cmd/api/main.go:18、19 · 3 段先",
];
const nearTest = "- TestCalcTotal · internal/order/price_test.go:25 · テスト · 直接";
const farTest = "- TestPlaceOrder · internal/order/service_test.go:41 · テスト · 2 段先";

for (const { depth, count, range, places } of [
  { depth: "1", count: "2 件 · テスト 1 件", range: " · 1 段だけ", places: [...nearPlaces, nearTest] },
  {
    depth: "3",
    count: "5 件 · テスト 2 件",
    range: " · 3 段まで",
    places: [...nearPlaces, ...farPlaces, nearTest, farTest],
  },
  {
    depth: "all",
    count: "6 件 · テスト 2 件",
    range: "",
    places: [...nearPlaces, ...farPlaces, "- main · cmd/api/main.go:12 · 4 段先", nearTest, farTest],
  },
]) {
  test(`FUN-05、NAV-05。画面と同じ件数と場所を写し、写した件数を知らせる（depth=${depth}）`, async ({ page }) => {
    await openSampleTree(page, { view: "map", depth });

    const copied = await copy(page);

    expect(copied).toBe(
      [`CalcTotal（internal/order/price.go:6）を直したら見る場所`, `${count}${range}`, "", ...places].join("\n"),
    );
    await expect(placeCount(page)).toHaveText(`${count}${range}`);
    await expect(toast(page)).toHaveText(`直したら見る場所 ${count}を写しました`);
    expect(await placesOf(page)).toHaveLength(places.length);
  });
}

test("FUN-05、NFR-01。描いていない行と、「ほか N 行」に省いた行も、すべて写す", async ({ page }) => {
  const names = Array.from({ length: callers }, (_, i) => `Use${i}`);
  const data = functionMapOf(
    [{ name: "Root", depth: 0 }, ...names.map((name) => ({ name, depth: 1 }))],
    names.map((name) => `${name} > Root`),
  );
  const lines = Array.from({ length: manyLines }, (_, i) => i + 1);
  const calls = data.calls.map((call, i) => (i === 0 ? { ...call, lines } : call));
  await openMade(page, { ...data, calls });
  await expect(placeCount(page)).toHaveText("4,000 件 · テスト 0 件");

  const [title, count, , first, ...rest] = (await copy(page)).split("\n");

  expect(title).toBe("Root（m/m.go:1）を直したら見る場所");
  expect(count).toBe("4,000 件 · テスト 0 件");
  expect(first).toBe(`- Use0 · m/m.go:${lines.join("、")} · 直接`);
  expect(rest).toStrictEqual(names.map((name, i) => `- ${name} · m/m.go:${i + 1} · 直接`).slice(1));
});

test("NAV-05。通知は 3 秒で消え、続けて押すと数え直す。フォーカスを奪わず、画面を移っても残りの間は出す", async ({
  page,
}) => {
  await page.clock.install({ time: 0 });
  await openSampleTree(page);
  await expect(placeRows(page).first()).toBeVisible();
  await page.clock.pauseAt(pausedAtMs);

  await copyButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(toast(page)).toBeVisible();
  await expect(copyButton(page)).toBeFocused();
  await page.clock.runFor(shownMs - 1);
  await expect(toast(page)).toBeVisible();

  await copy(page);
  await page.clock.runFor(shownMs - 1);
  await expect(toast(page)).toBeVisible();
  await page.goto("/#/projects");
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  await expect(toast(page)).toBeVisible();
  await page.clock.runFor(1);
  await expect(toast(page)).toHaveCount(0);
});

for (const { how, breakClipboard } of [
  {
    how: "ブラウザが断る",
    breakClipboard: () => {
      navigator.clipboard.writeText = async () => {
        await Promise.reject(new DOMException("denied", "NotAllowedError"));
      };
    },
  },
  {
    how: "clipboard がない",
    breakClipboard: () => {
      Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });
    },
  },
]) {
  test(`FUN-05。写せなければ、写したと言わずに知らせる。選び直すと消す（${how}）`, async ({ page }) => {
    await page.addInitScript(breakClipboard);
    await openSampleTree(page, { view: "map" });

    await copyButton(page).click();

    await expect(failure(page)).toContainText("写せませんでした");
    // toHaveCount は、出ていた通知が消えるまで待ってしまう
    expect(await toast(page).count()).toBe(0);

    await functionBox(page, functionOf(placeOrder)).click();
    await expect(placeList(page).getByRole("heading")).toHaveText("Service.PlaceOrder を直したら見る場所");
    await expect(failure(page)).toHaveCount(0);
  });
}

test("FUN-05。写せなかった後に写せたら、写せなかったことを消す", async ({ page }) => {
  await openSampleTree(page);
  await page.evaluate(() => {
    const { clipboard } = navigator;
    const write = clipboard.writeText.bind(clipboard);
    clipboard.writeText = async () => {
      clipboard.writeText = write;
      await Promise.reject(new DOMException("denied", "NotAllowedError"));
    };
  });
  await copyButton(page).click();
  await expect(failure(page)).toBeVisible();

  await copyButton(page).click();

  await expect(toast(page)).toBeVisible();
  await expect(failure(page)).toHaveCount(0);
});

// 1100 は、左の 2 つの欄を開いたままで、図の欄が最も狭くなる幅
for (const { width } of [{ width: 1440 }, { width: 1100 }]) {
  test(`NAV-05、MAP-15。幅 ${width} で、通知は、写した一覧と、画面の下に留めた拡大の部品に重ならない`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    const names = Array.from({ length: 100 }, (_, i) => `Use${i}`);
    const data = functionMapOf(
      [{ name: "Root", depth: 0 }, ...names.map((name) => ({ name, depth: 1 }))],
      names.map((name) => `${name} > Root`),
    );
    await page.clock.install({ time: 0 });
    await openMade(page, data, { file: "m/m.go", function: "app/Root", line: "1", open: "left1-400" });
    await expect(placeCount(page)).toBeVisible();
    await page.clock.pauseAt(pausedAtMs);

    await copy(page);

    const notice = toast(page).locator("span");
    const shown = await rectOf(notice);
    const list = await rectOf(placeList(page));
    expect(shown.x + shown.width).toBeLessThanOrEqual(list.x);

    await page.evaluate(() => globalThis.scrollTo({ top: 0 }));
    const controls = page.locator(".map-zoom fieldset");
    await expect(controls).toBeInViewport({ ratio: 1 });
    const zoom = await rectOf(controls);
    // 図が短くて、通知と同じ高さに留まっていなければ、重ならないのは当たり前になる
    expect(zoom.y + zoom.height).toBeGreaterThan(shown.y);
    expect(shown.x + shown.width).toBeLessThanOrEqual(zoom.x);
  });
}

test("FUN-05。写す場所がないときと、ファイルの単位では、ボタンを出さない", async ({ page }) => {
  await openMade(page, functionMapOf([{ name: "Alone", depth: 0 }], ["Alone > Alone"]));
  await expect(placeCount(page)).toHaveText("0 件 · テスト 0 件");
  await expect(copyButton(page)).toHaveCount(0);

  await openFile(page, pricePath);
  await expect(placeCount(page)).toHaveText("5 件 · テスト 2 件");
  await expect(copyButton(page)).toHaveCount(0);
});
