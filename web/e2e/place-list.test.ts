// MAP-10。「直したら見る場所」の一覧
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { fileBox, hashParams, impactSwitch, openFile, pricePath, servicePath } from "./file-map-helpers";
import { chosen, entries, functionBox, idOf, openMade } from "./function-map-helpers";
import { calcTotal, functionMapOf, functionOf, placeOrder } from "./function-server";
import { callRow, callTree, openSampleTree, sideButton, stagesInMap, viewButton } from "./function-tree-helpers";
import { placeCount, placeList, placeRows, placesOf } from "./place-list-helpers";

const orderPath = "internal/handler/order.go";
const calcTotalPlaces = [
  "Service.PlaceOrder internal/order/service.go:23 直接",
  "Quote internal/order/quote.go:41 直接",
  "OrderHandler.Create internal/handler/order.go:20 2 段先",
  "QuoteHandler.Get internal/handler/quote.go:22 2 段先",
  "RegisterRoutes cmd/api/main.go:18 ほか 1 行 3 段先",
  "main cmd/api/main.go:12 4 段先",
  "TestCalcTotal internal/order/price_test.go:25 テスト 直接",
  "TestPlaceOrder internal/order/service_test.go:41 テスト 2 段先",
];

async function openCalcTotal(page: Page, more: Record<string, string> = {}) {
  await openSampleTree(page, { view: "map", ...more });
}

// expected.json の影響から、limit の段までの、関数の id と段
function impactsOf(fullName: string, limit: number) {
  const found = expected.functionImpacts.find((c) => c.limit === 0 && c.from[0] === fullName)?.impacts ?? [];
  expect(found.length).toBeGreaterThan(0);
  return found
    .filter((impact) => limit === 0 || impact.depth <= limit)
    .map(({ name, depth }): [string, number] => [idOf(functionOf(name)), depth]);
}

for (const { depth, limit, count } of [
  { depth: "1", limit: 1, count: "2 件 · テスト 1 件 · 1 段だけ" },
  { depth: "3", limit: 3, count: "5 件 · テスト 2 件 · 3 段まで" },
  { depth: "all", limit: 0, count: "6 件 · テスト 2 件" },
]) {
  test(`MAP-10、FUN-03。関数の単位で、図の左と同じ関数を 1 件 1 行で出し、テストを別に数える（depth=${depth}）`, async ({
    page,
  }) => {
    await openCalcTotal(page, { depth });

    await expect(placeCount(page)).toHaveText(count);
    await expect(placeList(page).getByRole("heading")).toHaveText("CalcTotal を直したら見る場所");
    const places = await placesOf(page);
    const impacts = impactsOf(calcTotal, limit);
    expect(places.map(({ id }) => id).toSorted()).toStrictEqual(impacts.map(([id]) => id).toSorted());
    const stages = await stagesInMap(page, idOf(functionOf(calcTotal)));
    expect(Object.fromEntries(Object.entries(stages).filter(([, stage]) => stage > 0))).toStrictEqual(
      Object.fromEntries(impacts),
    );
    const far = limit === 0 ? Number.POSITIVE_INFINITY : limit;
    expect(places.map(({ text }) => text)).toStrictEqual(
      calcTotalPlaces.filter((text) => Number(/(\d+) 段先$/u.exec(text)?.[1] ?? 1) <= far),
    );
  });
}

test("MAP-10、FUN-04。木でも同じ一覧を、届く入口の下に出す。木の向きを変えても、呼んでいる側のまま", async ({
  page,
}) => {
  await openSampleTree(page);
  await expect(placeCount(page)).toHaveText("5 件 · テスト 2 件 · 3 段まで");
  const before = await placesOf(page);
  const [band, list] = await page.evaluate(async () => {
    await document.fonts.ready;
    return [".reached-entries", ".place-list"].map((selector) => {
      const { top, bottom } = document.querySelector(selector)?.getBoundingClientRect() ?? { top: 0, bottom: 0 };
      return { top, bottom };
    });
  });
  expect(band?.bottom).toBeGreaterThan(0);
  expect(band?.bottom).toBeLessThanOrEqual(list?.top ?? 0);

  await sideButton(page, "呼ばれる側").click();
  await expect(callRow(page, "applyDiscount")).toBeVisible();

  await expect(placeCount(page)).toHaveText("5 件 · テスト 2 件 · 3 段まで");
  expect(await placesOf(page)).toStrictEqual(before);
});

for (const { file, count } of [
  { file: pricePath, count: "5 件 · テスト 2 件" },
  { file: servicePath, count: "2 件 · テスト 1 件" },
]) {
  test(`MAP-10。ファイルの単位で、図の左と同じファイルを出し、テストを別に数える（${file}）`, async ({ page }) => {
    await openFile(page, file);

    await expect(placeCount(page)).toHaveText(count);
    await expect(placeList(page).getByRole("heading")).toHaveText(`${file.split("/").at(-1)} を直したら見る場所`);
    const impacts = expected.fileImpacts.find((c) => c.limit === 0 && c.from[0] === file)?.impacts ?? [];
    const texts = [...impacts.filter((impact) => !impact.test), ...impacts.filter((impact) => impact.test)].map(
      ({ name, depth, test: isTest, functions }) => {
        const more = functions.length > 1 ? ` ほか ${functions.length - 1}` : "";
        const step = depth === 1 ? "直接" : `${depth} 段先`;
        return `${name} ${functionOf(functions[0] ?? "").name}${more} ${isTest ? "テスト " : ""}${step}`;
      },
    );
    expect((await placesOf(page)).map(({ text }) => text)).toStrictEqual(texts);
    const stages = await stagesInMap(page, file);
    expect(Object.fromEntries(Object.entries(stages).filter(([, stage]) => stage > 0))).toStrictEqual(
      Object.fromEntries(impacts.map(({ name, depth }) => [name, depth])),
    );
    await expect(entries(page)).toHaveCount(0);
  });
}

test("MAP-10。関数の行を押すと、図と深さのまま選び直し、選んだ箱にフォーカスを移す。「戻る」で前の一覧に戻る", async ({
  page,
}) => {
  await openCalcTotal(page, { depth: "all" });

  await placeRows(page).filter({ hasText: "Service.PlaceOrder" }).click();

  await expect(placeList(page).getByRole("heading")).toHaveText("Service.PlaceOrder を直したら見る場所");
  // 行に出すのは呼び出しの行で、選ぶのは関数の始まる行
  expect(hashParams(page)).toStrictEqual({ ...hashParams(page), ...chosen(placeOrder), depth: "all", view: "map" });
  await expect(functionBox(page, functionOf(placeOrder))).toBeFocused();
  await expect(functionBox(page, functionOf(placeOrder))).toBeInViewport({ ratio: 1 });

  await page.goBack();
  await expect(placeCount(page)).toHaveText("6 件 · テスト 2 件");
});

test("MAP-10、NAV-07。木のまま、矢印、End、Home で行を移り、Enter で選び直して、木にフォーカスを移す", async ({
  page,
}) => {
  await openSampleTree(page);
  const list = placeList(page).getByRole("tree");
  await list.focus();
  await page.keyboard.press("End");
  await expect(placeRows(page).last()).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("Home");
  await page.keyboard.press("ArrowDown");
  await expect(placeList(page).getByRole("treeitem", { name: /^Quote 直接/u })).toHaveAttribute(
    "aria-selected",
    "true",
  );

  await page.keyboard.press("Enter");

  await expect(placeList(page).getByRole("heading")).toHaveText("Quote を直したら見る場所");
  expect(hashParams(page).view).toBe("tree");
  await expect(callTree(page)).toBeFocused();
});

test("MAP-10。ファイルの行を押すと、ファイルの単位のまま選び直し、前のファイルの行を外す", async ({ page }) => {
  await openFile(page, pricePath, { function: calcTotal, line: "6" });

  await placeRows(page).filter({ hasText: orderPath }).click();

  await expect(fileBox(page, orderPath)).toBeFocused();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: orderPath });
});

test("MAP-08、MAP-10。影響の色を消すと、「直接」の色を消し、文字とテストの色は残す", async ({ page }) => {
  await openCalcTotal(page);
  const direct = placeRows(page).first().getByText("直接", { exact: true });
  const indirect = placeRows(page).getByText("2 段先", { exact: true }).first();
  const tested = placeRows(page).getByText("テスト", { exact: true }).first();
  const colorOf = async (badge: typeof direct) =>
    await badge.evaluate((element) => getComputedStyle(element).backgroundColor);
  const plain = await colorOf(indirect);
  const green = await colorOf(tested);
  expect(await colorOf(direct)).not.toBe(plain);
  expect(green).not.toBe(plain);

  await impactSwitch(page).click();

  await expect(direct).toHaveCSS("background-color", plain);
  await expect(tested).toHaveCSS("background-color", green);
});

test("MAP-10。互いに呼び合う関数は入れ、選んだ関数と、呼ばれる側だけの関数は入れない。呼ぶ行は 1 段手前へのものだけ", async ({
  page,
}) => {
  const data = functionMapOf(
    [
      { name: "Root", depth: 0 },
      { name: "Pair", depth: 1 },
      { name: "Far", depth: 2 },
      { name: "Leaf", depth: -1 },
    ],
    ["Root > Root", "Pair > Root", "Root > Pair", "Far > Pair", "Pair > Far", "Far > Far", "Root > Leaf"],
  );

  await openMade(page, data);

  expect((await placesOf(page)).map(({ text }) => text)).toStrictEqual(["Pair m/m.go:2 直接", "Far m/m.go:4 2 段先"]);
  await expect(placeCount(page)).toHaveText("2 件 · テスト 0 件");
});

test("NAV-06。見る場所がなければ、0 件であることと理由を文で出す", async ({ page }) => {
  await openMade(page, functionMapOf([{ name: "Alone", depth: 0 }], ["Alone > Alone"]));
  await expect(placeCount(page)).toHaveText("0 件 · テスト 0 件");
  await expect(placeList(page)).toContainText(
    "Alone を呼んでいるほかの関数は、このリポジトリの中に見つかりませんでした。",
  );
  await expect(placeList(page).getByRole("tree")).toHaveCount(0);

  await openFile(page, "cmd/api/main.go");
  await expect(placeCount(page)).toHaveText("0 件 · テスト 0 件");
  await expect(placeList(page)).toContainText(
    "main.go の関数を呼んでいるほかのファイルは、このリポジトリの中に見つかりませんでした。",
  );
});

test("図と木を切り替えても、一覧で移った行を保つ", async ({ page }) => {
  await openCalcTotal(page);
  await placeList(page).getByRole("tree").focus();
  await page.keyboard.press("End");

  await viewButton(page, "木").click();

  await expect(callTree(page)).toBeVisible();
  await expect(placeRows(page).last()).toHaveAttribute("aria-selected", "true");
});
