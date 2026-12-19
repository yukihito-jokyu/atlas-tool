// FUN-03。たどる深さを選ぶメニュー
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { MapFunction } from "../src/api-types";
import { code, drawnLines, hashParams } from "./file-map-helpers";
import {
  answerAll,
  chooseDepth,
  chosen,
  counts,
  depthButton,
  depthMenu,
  entries,
  functionBox,
  functionHash,
  idOf,
  openMade,
  unitButton,
} from "./function-map-helpers";
import {
  answerFunctionMap,
  calcTotal,
  functionMapOf,
  functionOf,
  placeOrder,
  sampleFunctionMap,
} from "./function-server";
import { overlapsIn } from "./overlaps";
import { boxIn, isInside, measure, press, zoomText } from "./zoom-helpers";

const { file: pricePath } = chosen(calcTotal);
// 「ほか N」を 1 度押すと、すべて出る数
const callers = 20;
const farStages = 7;
const deepStages = 300;
const wideEvery = 10;
const inFunctions = { project: "shop-api", unit: "function" };

async function openSample(page: Page, more: Record<string, string> = {}) {
  await answerAll(page);
  const asked = await answerFunctionMap(page, ({ file, fullName, depth }) => ({
    json: sampleFunctionMap(file, fullName, depth),
  }));
  await page.goto(functionHash({ ...chosen(calcTotal), ...more }));
  return asked;
}

async function drawnFunctions(page: Page) {
  return (
    await page
      .locator(".map-card [data-path]")
      .evaluateAll((boxes) => boxes.map((box) => (box as HTMLElement).dataset.path))
  ).toSorted();
}

for (const { depth, label, hint } of [
  { depth: "1", label: "1 段だけ", hint: "呼んでいる側は、1 段だけを出しています。" },
  { depth: "3", label: "3 段まで", hint: "呼んでいる側は、3 段までを出しています。" },
  { depth: "all", label: "すべて", hint: "" },
]) {
  test(`FUN-03。「${label}」を選ぶと、その深さの関数だけが出て、数と届く入口は変わらない`, async ({ page }) => {
    const data = sampleFunctionMap(pricePath, calcTotal, depth);
    // 選ぶと変わることを見るため、ほかの深さから始める
    const asked = await openSample(page, { depth: depth === "all" ? "1" : "all" });
    await expect(depthButton(page)).not.toHaveText(label);

    await chooseDepth(page, label);

    await expect(depthButton(page)).toHaveText(label);
    await expect
      .poll(() => drawnFunctions(page))
      .toStrictEqual((data.functions ?? []).map((fn) => idOf(fn)).toSorted());
    await expect.poll(async () => (await drawnLines(page)).length).toBe(data.calls?.length);
    expect(asked.at(-1)?.depth).toBe(depth);
    expect(hashParams(page)).toStrictEqual({ ...inFunctions, ...chosen(calcTotal), depth });
    await expect(page.locator(".function-map > .map-hint")).toHaveText(hint === "" ? [] : new RegExp(`^${hint}`, "u"));
    await expect(counts(page)).toContainText("CalcTotal を呼んでいる関数 2 · テスト 1");
    await expect(counts(page)).toContainText("CalcTotal が呼ぶ関数 2");
    await expect(entries(page).getByRole("heading")).toHaveText("届く入口 2");
    expect((await overlapsIn(page)).problems).toStrictEqual([]);
  });
}

test("NAV-03。選ばないときと、値が壊れているときは 3 段までにし、選び直すと「戻る」で前の深さに戻る", async ({
  page,
}) => {
  const asked = await openSample(page);
  await expect(depthButton(page)).toHaveText("3 段まで");
  await expect(functionBox(page, functionOf(calcTotal))).toBeVisible();
  expect(hashParams(page).depth).toBeUndefined();

  await chooseDepth(page, "すべて");
  await chooseDepth(page, "1 段だけ");
  await expect.poll(() => hashParams(page).depth).toBe("1");
  // 選んでいる深さを押し直しても、履歴に積まない
  await chooseDepth(page, "1 段だけ");
  await expect(depthButton(page)).toBeFocused();

  await page.goBack();
  await expect(depthButton(page)).toHaveText("すべて");
  await page.goBack();
  await expect(depthButton(page)).toHaveText("3 段まで");
  expect(hashParams(page).depth).toBeUndefined();

  await page.goto(functionHash({ ...chosen(calcTotal), depth: "2" }));
  await expect(depthButton(page)).toHaveText("3 段まで");
  await expect.poll(() => asked.at(-1)?.depth).toBe("3");
});

test("FUN-03。別の関数を選び直しても、単位を変えて戻っても、深さを保つ。ほかの単位にはメニューを出さない", async ({
  page,
}) => {
  const asked = await openSample(page, { depth: "1" });
  const [, caller] = sampleFunctionMap(pricePath, calcTotal).functions ?? [];

  await functionBox(page, caller as MapFunction).click();

  await expect.poll(() => hashParams(page)).toStrictEqual({ ...inFunctions, ...chosen(placeOrder), depth: "1" });
  await expect(depthButton(page)).toHaveText("1 段だけ");
  await expect
    .poll(() => asked.at(-1))
    .toStrictEqual({
      file: chosen(placeOrder).file,
      fullName: placeOrder,
      line: chosen(placeOrder).line,
      depth: "1",
    });

  await unitButton(page, "ファイル").click();
  await expect(depthButton(page)).toHaveCount(0);
  await unitButton(page, "ディレクトリ").click();
  await expect(depthButton(page)).toHaveCount(0);
  await unitButton(page, "関数").click();
  await expect(depthButton(page)).toHaveText("1 段だけ");
});

test("メニューは、矢印と Enter で選べ、Esc と外を押すことで閉じる。選ぶか Esc で閉じると、フォーカスがボタンに戻る", async ({
  page,
}) => {
  await openSample(page);
  const items = depthMenu(page).getByRole("menuitem");
  await depthButton(page).focus();

  await page.keyboard.press("Enter");
  await expect(items).toHaveText([/^1 段だけ/u, /^3 段まで/u, /^すべて/u]);
  await expect(depthMenu(page).locator('[aria-current="true"]')).toHaveText(/^3 段まで/u);
  await expect(items.first()).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(items.last()).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(depthMenu(page)).toHaveCount(0);
  await expect(depthButton(page)).toBeFocused();

  await page.keyboard.press("ArrowUp");
  await expect(items.last()).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(depthMenu(page)).toHaveCount(0);
  await expect(depthButton(page)).toHaveText("すべて");
  await expect(depthButton(page)).toBeFocused();

  await depthButton(page).click();
  await expect(depthMenu(page)).toBeVisible();
  await page.getByRole("heading", { name: "つながり", level: 1 }).click();
  await expect(depthMenu(page)).toHaveCount(0);
  await expect(depthButton(page)).toHaveText("すべて");
});

test("深さを変えると、「ほか N」で開いた列とコードの送りは保ち、倍率は 100% に戻して、選んだ関数を見せる", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 400 });
  const names = Array.from({ length: callers }, (_, i) => `Caller${i}`);
  const near = [{ name: "Log", file: chosen(placeOrder).file, depth: 0 }, ...names.map((name) => ({ name, depth: 1 }))];
  const calls = names.map((name) => `${name} > Log`);
  const far = Array.from({ length: farStages }, (_, i) => ({ name: `Far${i}`, depth: i + 1 + 1 }));
  const farCalls = far.map(({ name }, i) => `${name} > ${far[i - 1]?.name ?? "Caller0"}`);
  const deep = functionMapOf([...near, ...far], [...calls, ...farCalls]);
  const [selected] = deep.functions as [MapFunction];
  await answerAll(page);
  await answerFunctionMap(page, ({ depth }) => ({ json: depth === "all" ? deep : functionMapOf(near, calls) }));
  const { file, fullName, line } = selected;
  await page.goto(functionHash({ file, function: fullName, line: String(line), open: "left1-20" }));
  await expect(page.locator(".map-card [data-path]")).toHaveCount(near.length);
  await press(page, "縮小する");
  await expect(zoomText(page)).toHaveText("75%");
  const body = code(page).locator(".code-body");
  const top = await body.evaluate((element) => {
    element.scrollTo({ top: element.scrollTop + 1 });
    return element.scrollTop;
  });

  await depthButton(page).focus();
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Enter");

  await expect(page.locator(".map-card [data-path]")).toHaveCount(near.length + far.length);
  expect(hashParams(page).open).toBe("left1-20");
  await expect(zoomText(page)).toHaveText("100%");
  const measured = await measure(page);
  expect(
    isInside({ ...boxIn(measured, idOf(selected)), top: 0, bottom: 0 }, { ...measured.area, top: 0, bottom: 0 }),
  ).toBe(true);
  expect(await body.evaluate((element) => element.scrollTop)).toBe(top);
});

test("NFR-01。数百段たどっても、選んだ関数を初めから見せ、最も先の段まで、重ならずに読める", async ({ page }) => {
  const steps = Array.from({ length: deepStages + 1 }, (_, i) => ({ name: `Step${i}`, depth: i }));
  // 10 段ごとに、「ほか N」にまとめる数の関数から呼ぶ
  const sides = steps
    .filter(({ depth }) => depth > 0 && depth < deepStages && depth % wideEvery === 0)
    .flatMap(({ depth }) => Array.from({ length: wideEvery }, (_, i) => ({ name: `Side${depth}x${i}`, depth })));
  const calls = [...steps.slice(1), ...sides].map(({ name, depth }) => `${name} > Step${depth - 1}`);
  const data = functionMapOf([...steps, ...sides], calls);
  const [selected] = data.functions as [MapFunction];
  const last = data.functions[deepStages] as MapFunction;
  await page.setViewportSize({ width: 1440, height: 900 });
  await openMade(page, { ...data, depth: 0 }, { depth: "all" });

  await expect(functionBox(page, selected)).toBeInViewport({ ratio: 1 });
  expect((await overlapsIn(page)).problems).toStrictEqual([]);

  await functionBox(page, last).focus();
  await expect(functionBox(page, last)).toBeInViewport({ ratio: 1 });
  await functionBox(page, last).click();
  await expect.poll(() => hashParams(page).function).toBe(last.fullName);
  expect(hashParams(page).depth).toBe("all");
});
