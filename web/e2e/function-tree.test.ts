// FUN-02。関数の木
import { expect, test } from "@playwright/test";

import type { MapFunction } from "../src/api-types";
import { hashParams } from "./file-map-helpers";
import { chosen, counts, entries, functionHash, idOf, unitButton } from "./function-map-helpers";
import { calcTotal, functionMapOf, sampleFunctionMap } from "./function-server";
import {
  callersOfCalcTotal,
  callRow,
  callTree,
  inTree,
  openSampleTree,
  openTree,
  outline,
  rowsOf,
  sideButton,
  stagesInMap,
  viewButton,
} from "./function-tree-helpers";

function badgeOf(depth: number) {
  return { 0: "選択中", 1: "直接" }[depth] ?? `${depth} 段先`;
}

for (const { depth, rows } of [
  { depth: "1", rows: callersOfCalcTotal.filter((row) => /^ {0,2}\S/u.test(row)) },
  { depth: "3", rows: callersOfCalcTotal },
  {
    depth: "all",
    rows: [
      ...callersOfCalcTotal.slice(0, callersOfCalcTotal.findIndex((row) => row.includes("/orders")) + 1),
      "        main 4 段先",
      ...callersOfCalcTotal
        .slice(callersOfCalcTotal.findIndex((row) => row.includes("TestPlaceOrder")))
        .map((row) => (row.includes("/quotes") ? `${row} 上の行と同じ` : row)),
    ],
  },
]) {
  test(`FUN-02、FUN-03。深さ ${depth} の木に、図と同じ関数を、図と同じ段で出す`, async ({ page }) => {
    const data = sampleFunctionMap(chosen(calcTotal).file, calcTotal, depth);
    const [selected] = data.functions as [MapFunction];
    await openSampleTree(page, { depth });

    expect(await outline(page)).toStrictEqual(rows);
    const drawn = await rowsOf(page);

    await viewButton(page, "図").click();
    await expect(page.locator(".map-card [data-path]")).toHaveCount((data.functions ?? []).length);
    const stages = await stagesInMap(page, idOf(selected));
    const callers = Object.entries(stages).filter(([, stage]) => stage >= 0);
    expect([...new Set(drawn.map(({ id }) => id))].toSorted()).toStrictEqual(callers.map(([id]) => id).toSorted());
    for (const { id, text } of drawn) {
      expect(text).toContain(` ${badgeOf(stages[id] ?? Number.NaN)}`);
    }
  });
}

test("FUN-02。呼んでいる側の行には、呼び出しを書いた場所を出し、入口と届く入口の帯も出す。拡大と縮小は出さない", async ({
  page,
}) => {
  await openSampleTree(page);

  expect((await rowsOf(page)).map(({ place }) => place)).toStrictEqual([
    "internal/order/price.go:6",
    "internal/order/service.go:23",
    "internal/handler/order.go:20",
    "cmd/api/main.go:18",
    "internal/order/service_test.go:41",
    "internal/order/quote.go:41",
    "internal/handler/quote.go:22",
    "cmd/api/main.go:19",
    "internal/order/price_test.go:25",
  ]);
  await expect(callRow(page, "CalcTotal")).toHaveAttribute("aria-current", "true");
  await expect(callRow(page, "Service\\.PlaceOrder")).toHaveAccessibleName(
    "Service.PlaceOrder 直接 internal/order/service.go:23",
  );
  await expect(entries(page).getByRole("listitem")).toHaveText(["POST /orders", "GET /quotes"]);
  await expect(page.getByText("呼んでいる側は、3 段までを出しています。")).toBeVisible();
  await expect(page.getByRole("group", { name: "図の大きさ" })).toHaveCount(0);
});

for (const { name, functions, calls, rows } of [
  {
    name: "自分を呼ぶ関数",
    functions: { A: 0, B: 1 },
    calls: ["A > A", "B > A", "B > B"],
    rows: ["A 選択中", "  A 選択中 くり返し", "  B 直接", "    B 直接 くり返し"],
  },
  {
    name: "互いに呼び合う関数",
    functions: { A: 0, B: 1, C: 2, D: 2 },
    calls: ["A > B", "B > A", "C > B", "C > D", "D > B", "D > C"],
    rows: [
      "A 選択中",
      "  B 直接",
      "    A 選択中 くり返し",
      "    C 2 段先",
      "      D 2 段先 下の行と同じ",
      "    D 2 段先",
      "      C 2 段先 上の行と同じ",
    ],
  },
  {
    name: "いくつもの道筋がある関数",
    functions: { A: 0, B: 1, C: 1, D: 2, E: 3 },
    calls: ["B > A", "C > A", "C > B", "D > B", "D > C", "E > D", "B > E"],
    rows: [
      "A 選択中",
      "  B 直接",
      "    C 直接 下の行と同じ",
      "    D 2 段先",
      "      E 3 段先",
      "        B 直接 くり返し",
      "  C 直接",
      "    D 2 段先 上の行と同じ",
    ],
  },
]) {
  test(`FUN-02。${name}も、呼び出しごとに 1 行ずつ出し、子は 1 か所だけに出して終わる`, async ({ page }) => {
    const drawn = Object.entries(functions).map(([fn, depth]) => ({ name: fn, depth }));
    await openTree(page, functionMapOf(drawn, calls), { depth: "all" });

    expect(await outline(page)).toStrictEqual(rows);
  });
}

test("FUN-02。呼ぶ行がいくつもあれば初めの行と残りの数を、登録する入口がいくつもあれば初めの入口と残りの数を出す", async ({
  page,
}) => {
  const routes = ["/a", "/b", ""].map((path, i) => ({ method: "GET", path, file: "m/m.go", line: i + 1, calls: [0] }));
  const data = functionMapOf(
    [
      { name: "Auth", depth: 0 },
      { name: "Routes", depth: 1 },
    ],
    ["Routes > Auth"],
    routes,
  );
  await openTree(page, { ...data, calls: [{ from: 1, to: 0, lines: routes.map(({ line }) => line) }] });

  expect((await rowsOf(page)).at(-1)).toMatchObject({
    text: "Routes 入口 GET /a ほか 2 直接",
    place: "m/m.go:1 ほか 2 行",
  });
  await expect(callRow(page, "Routes")).toHaveAccessibleName(
    "Routes 入口 GET /a、GET /b、GET m/m.go:3 直接 m/m.go:1 ほか 2 行",
  );
  await expect(callRow(page, "Routes")).toHaveAttribute(
    "title",
    "app/Routes m/m.go:1、2、3 入口 GET /a、GET /b、GET m/m.go:3",
  );
});

test("FUN-02。呼ばれる側に切り替えると、選んだ関数がじかに呼ぶ関数だけを出し、深さが効かないことを文で出す", async ({
  page,
}) => {
  await openSampleTree(page, { depth: "1" });

  await sideButton(page, "呼ばれる側").click();

  await expect(sideButton(page, "呼ばれる側")).toHaveAttribute("aria-pressed", "true");
  expect(await outline(page)).toStrictEqual(["CalcTotal 選択中", "  Item.Subtotal", "  applyDiscount"]);
  // 呼ばれる側は、定義の場所を出す
  expect((await rowsOf(page)).map(({ place }) => place).slice(1)).toStrictEqual([
    "internal/model/item.go:8",
    "internal/order/price.go:16",
  ]);
  await expect(counts(page)).toContainText("CalcTotal が呼ぶ関数 2");
  await expect(page.locator(".function-map > .map-hint")).toHaveText(
    "呼ばれる側は、CalcTotal がじかに呼ぶ関数だけを出しています。たどる深さで変わるのは、呼んでいる側だけです。",
  );
  await expect(page.getByRole("button", { name: "すべて閉じる" })).toHaveCount(0);
  expect(hashParams(page)).toStrictEqual({ ...inTree, ...chosen(calcTotal), depth: "1", side: "callees" });

  await page.goBack();
  await expect(sideButton(page, "呼んでいる側")).toHaveAttribute("aria-pressed", "true");
  await expect(callRow(page, "Quote")).toBeVisible();
});

test("FUN-02。呼ばれる側には、互いに呼び合う相手と自分も出し、相手には、図で出ている段を添える", async ({ page }) => {
  const data = functionMapOf(
    [
      { name: "A", depth: 0 },
      { name: "B", depth: 1 },
      { name: "C", depth: 2 },
      { name: "X", depth: -1 },
    ],
    ["A > A", "A > B", "B > A", "A > C", "C > B", "A > X"],
  );
  await openTree(page, data, { side: "callees" });

  expect(await outline(page)).toStrictEqual([
    "A 選択中",
    "  A 選択中 くり返し",
    "  B 呼んでいる側 直接",
    "  C 呼んでいる側 2 段先",
    "  X",
  ]);
});

test("NAV-06。呼んでいる関数も呼ぶ関数もないときは、ないことを文で出す", async ({ page }) => {
  await openTree(page, functionMapOf([{ name: "Alone", depth: 0 }], []));
  await expect(page.getByText("Alone を呼んでいる関数は見つかりませんでした。")).toBeVisible();
  expect(await outline(page)).toStrictEqual(["Alone 選択中"]);

  await sideButton(page, "呼ばれる側").click();
  await expect(page.getByText("Alone が呼ぶ関数は、このリポジトリの中に見つかりませんでした。")).toBeVisible();
});

test("NAV-03。図と木は URL の view に、向きは side に入れ、「戻る」で戻る。値がないか壊れていれば、図と、呼んでいる側にする", async ({
  page,
}) => {
  await openSampleTree(page, { view: "list", side: "both" });
  await expect(viewButton(page, "図")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".map-card")).toBeVisible();
  await expect(callTree(page)).toHaveCount(0);

  await page.goto(functionHash(chosen(calcTotal)));
  await viewButton(page, "木").click();
  await expect(callRow(page, "Quote")).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ ...inTree, ...chosen(calcTotal) });
  await page.goBack();
  await expect(page.locator(".map-card")).toBeVisible();

  // ほかの単位には出さず、戻ると木のままにする
  await page.goForward();
  await unitButton(page, "ファイル").click();
  await expect(viewButton(page, "木")).toHaveCount(0);
  await unitButton(page, "関数").click();
  await expect(callRow(page, "Quote")).toBeVisible();
});

test("MAP-08。影響範囲の色を消しても、段と入口の文字は残し、テストの色は変えない", async ({ page }) => {
  await openSampleTree(page);
  const colorOf = async (row: string, text: string) =>
    await callRow(page, row)
      .first()
      .locator(".call-badge", { hasText: text })
      .evaluate((badge) => getComputedStyle(badge).backgroundColor);
  const neutral = await colorOf("OrderHandler\\.Create", "2 段先");
  const tested = await colorOf("TestCalcTotal", "テスト");
  expect(await colorOf("Quote", "直接")).not.toBe(neutral);
  expect(await colorOf("RegisterRoutes", "入口")).not.toBe(neutral);

  await page.getByRole("switch", { name: "影響範囲を色で示す" }).click();

  await expect.poll(async () => await colorOf("Quote", "直接")).toBe(neutral);
  expect(await colorOf("RegisterRoutes", "入口")).toBe(neutral);
  expect(await colorOf("TestCalcTotal", "テスト")).toBe(tested);
  expect(await outline(page)).toStrictEqual(callersOfCalcTotal);
});
