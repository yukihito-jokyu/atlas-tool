import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { FunctionMapResponse, MapFunction } from "../src/api-types";
import { button, drawnLines, fileBox, hashParams } from "./file-map-helpers";
import { answerAll, chosen, counts, entries, functionBox, functionHash, idOf, openMade } from "./function-map-helpers";
import { calcTotal, functionMapOf, placeOrder, sampleFunctionMap } from "./function-server";
import { overlapsIn } from "./overlaps";
import { measure } from "./zoom-helpers";

const servicePath = "internal/order/service.go";
const more = 30;
const shown = 4;
const manyEntries = 8;
const firstEntries = 5;
const half = 2;

function linesOf({ functions, calls }: FunctionMapResponse) {
  const all = functions ?? [];
  return (calls ?? [])
    .map(({ from, to }) => {
      const [caller, callee] = [all[from], all[to]];
      if (caller === undefined || callee === undefined) {
        throw new Error("not in functions");
      }
      const kind = caller.test ? "test" : "impact";
      return `${idOf(caller)} > ${idOf(callee)} map-line-${from === 0 ? "plain" : kind}`;
    })
    .toSorted();
}

function markOf({ test: isTest, depth }: MapFunction) {
  if (depth === 0) {
    return "選択中";
  }
  if (isTest) {
    return "テスト";
  }
  return { [-1]: "", 1: "要確認" }[depth] ?? "間接に影響";
}

// 図の線のうち、選んだ関数に出入りするものを数える
async function countsInMap(page: Page, selected: string) {
  return await page.locator(".map-line").evaluateAll((lines, id) => {
    const joined = lines
      .map((line) => ({ from: line.dataset.from, to: line.dataset.to, test: line.matches(".map-line-test") }))
      .filter(({ from, to }) => from !== to);
    const into = joined.filter(({ to }) => to === id);
    return {
      callers: into.filter((line) => !line.test).length,
      tests: into.filter((line) => line.test).length,
      callees: joined.filter(({ from }) => from === id).length,
    };
  }, selected);
}

// 箱が、選んだ箱より左なら -1、右なら 1
async function sidesOf(page: Page, functions: MapFunction[]) {
  const { boxes } = await measure(page);
  const lefts = functions.map((fn) => boxes[idOf(fn)]?.left ?? Number.NaN);
  return lefts.map((left) => Math.sign(left - (lefts[0] ?? 0)));
}

for (const fullName of [calcTotal, placeOrder]) {
  test(`FUN-01、FUN-04、FUN-06。${fullName} の前後と届く入口を出し、コードの下の数は図の線と合う`, async ({ page }) => {
    const { file } = chosen(fullName);
    const data = sampleFunctionMap(file, fullName);
    const functions = data.functions as [MapFunction, ...MapFunction[]];
    const [selected] = functions;
    await answerAll(page);
    await page.goto(functionHash(chosen(fullName)));

    await expect(page.locator(".map-card [data-path]")).toHaveCount(functions.length);
    await Promise.all(
      functions.map(async (fn) => {
        await expect(functionBox(page, fn)).toHaveAccessibleName(
          `${markOf(fn)} ${fn.name} ${fn.file}:${fn.line}`.trim(),
        );
      }),
    );
    expect(await drawnLines(page)).toStrictEqual(linesOf(data));

    expect(await sidesOf(page, functions)).toStrictEqual(
      functions.map(({ depth }) => (depth < 0 ? 1 : Math.sign(0 - depth))),
    );

    const { callers, tests, callees } = data.counts;
    await expect(counts(page).locator("p")).toHaveText([
      `${selected.name} を呼んでいる関数 ${callers} · テスト ${tests}`,
      `${selected.name} が呼ぶ関数 ${callees}`,
    ]);
    expect(await countsInMap(page, idOf(functions[0] as MapFunction))).toStrictEqual(data.counts);

    const reached = (data.entries ?? []).map(({ method, path }) => `${method} ${path}`);
    expect(reached.length).toBeGreaterThan(0);
    await expect(entries(page).getByRole("heading")).toHaveText(`届く入口 ${reached.length}`);
    await expect(entries(page).getByRole("listitem")).toHaveText(reached);
    await expect(page.getByText("呼んでいる側は、3 段までを出しています。")).toBeVisible();
    expect((await overlapsIn(page)).problems).toStrictEqual([]);
  });
}

test("FUN-06。コードの下から、呼んでいるファイルへ、ファイルの単位で移り、呼んでいる関数を見せる", async ({ page }) => {
  await answerAll(page);
  await page.goto(functionHash(chosen(calcTotal)));

  await counts(page).getByRole("link", { name: "呼んでいる service.go へ" }).click();

  await expect(fileBox(page, servicePath)).toHaveAttribute("aria-pressed", "true");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", ...chosen(placeOrder) });
  await expect(page.locator(".code-line[data-selected]").first()).toHaveAttribute("data-line", "18");
  await expect(counts(page)).toHaveCount(0);

  await page.goBack();
  await expect(counts(page)).toContainText("CalcTotal を呼んでいる関数 2");
});

test("FUN-01。箱を押すと、その関数を選び直して、フォーカスを移す。「戻る」で前の関数に戻る", async ({ page }) => {
  await answerAll(page);
  await page.goto(functionHash(chosen(calcTotal)));
  const [selected, first] = sampleFunctionMap(chosen(calcTotal).file, calcTotal).functions ?? [];
  if (selected === undefined || first === undefined) {
    throw new Error("no caller");
  }

  await functionBox(page, first).click();

  await expect(functionBox(page, first)).toHaveAttribute("aria-pressed", "true");
  await expect(functionBox(page, first)).toBeFocused();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "function", ...chosen(first.fullName) });

  await page.goBack();
  await expect(functionBox(page, selected)).toHaveAttribute("aria-pressed", "true");
});

test("自分を呼ぶ関数と、互いに呼び合う関数を、1 つずつの箱と、向きごとの線で出す", async ({ page }) => {
  const data = functionMapOf(
    [
      { name: "Expr", depth: 0 },
      { name: "Factor", depth: 1 },
      { name: "Parse", depth: 1 },
      { name: "Term", depth: 2 },
      { name: "log", depth: -1 },
    ],
    [
      "Expr > Expr",
      "Expr > Factor",
      "Expr > Term",
      "Expr > log",
      "Factor > Expr",
      "Factor > Term",
      "Parse > Expr",
      "Parse > Factor",
      "Term > Factor",
    ],
  );
  const [selected] = data.functions as [MapFunction];
  await openMade(page, data);

  await expect(page.locator(".map-card [data-path]")).toHaveCount(data.functions.length);
  expect(await drawnLines(page)).toStrictEqual(linesOf(data));
  expect(await countsInMap(page, idOf(selected))).toStrictEqual(data.counts);
  await expect(counts(page).locator("p")).toHaveText(["Expr を呼んでいる関数 2 · テスト 0", "Expr が呼ぶ関数 3"]);
  expect((await overlapsIn(page)).problems).toStrictEqual([]);
});

test("MAP-06、FUN-06。「ほか N」にまとめた分を足すと、コードの下の数と合う", async ({ page }) => {
  const names = Array.from({ length: more }, (_, i) => `Caller${String(i).padStart(half, "0")}`);
  const data = functionMapOf(
    [
      { name: "Log", depth: 0 },
      ...names.map((name) => ({ name, depth: 1 })),
      { name: "TestLog", file: "m/m_test.go", depth: 1 },
    ],
    // 初めはまとめる関数どうしの呼び出しも入れる
    [...[...names, "TestLog"].map((name) => `${name} > Log`), `${names.at(-1)} > ${names[more - half]}`],
  );
  const [selected, first] = data.functions as [MapFunction, MapFunction];
  await openMade(page, data);

  const fold = page.getByRole("button", { name: /^呼んでいる側 1 段目 ほか /u });
  await expect(fold).toHaveAccessibleName(
    `呼んでいる側 1 段目 ほか ${more + 1 - shown} 押すと 20 ずつ開く うちテスト 1`,
  );
  await expect(page.locator(".map-card [data-path]")).toHaveCount(shown + 1);
  await expect(counts(page)).toContainText(`Log を呼んでいる関数 ${more} · テスト 1`);
  await expect(page.locator(".map-line")).toHaveCount(shown + 1);

  await fold.click();
  await fold.click();
  await expect(page.locator(".map-card [data-path]")).toHaveCount(more + half);
  expect(await countsInMap(page, idOf(selected))).toStrictEqual(data.counts);

  // 同じファイルの別の関数を選んだ図に、開いた列を使わない
  expect(hashParams(page).open).toBeDefined();
  await functionBox(page, first).click();
  await expect.poll(() => hashParams(page).open).toBeUndefined();
});

test("MAP-09。名前とフォルダが同じ関数は、場所の全部と行で見分ける", async ({ page }) => {
  const init = { name: "init", file: "internal/setup/setup.go", depth: 1 };
  const data = functionMapOf(
    [
      { name: "prepare", depth: 0 },
      { ...init, line: 5 },
      { ...init, line: 7 },
      { name: "Service.Run", file: "internal/a/run.go", depth: 1 },
    ],
    [],
  );
  await openMade(page, data);

  const places = page.locator('.map-card [data-mark="direct"] .map-size');
  await expect(places).toHaveText(["a/run.go", "internal/setup/setup.go:5", "internal/setup/setup.go:7"]);
  await expect(page.locator(".map-card [data-path]")).toHaveCount(data.functions.length);
});

test("FUN-04、NAV-06。届く入口は、ないときは文で、多いときは 5 件と残りの数で、パスがわからないときは場所で出す", async ({
  page,
}) => {
  const routes = Array.from({ length: manyEntries }, (_, i) => ({
    method: i === 0 ? "" : "GET",
    path: i === 0 ? "" : `/items/${i}`,
    file: "api/routes.go",
    line: i + 1,
    calls: [],
  }));
  const selected = [{ name: "Log", depth: 0 }];
  await openMade(page, functionMapOf(selected, [], routes));

  await expect(entries(page).getByRole("heading")).toHaveText(`届く入口 ${manyEntries}`);
  await expect(entries(page).getByRole("listitem")).toHaveCount(firstEntries);
  await expect(entries(page).getByRole("listitem").first()).toHaveText("api/routes.go:1");
  await expect(page.getByText("段までを出しています")).toHaveCount(0);
  await button(page, `ほか ${manyEntries - firstEntries} 件を出す`).click();
  await expect(entries(page).getByRole("listitem")).toHaveCount(manyEntries);

  await openMade(page, functionMapOf(selected, []));
  await page.reload();
  await expect(page.getByText("届く入口は見つかりません。")).toBeVisible();
  await expect(entries(page)).toHaveCount(0);
  // 呼んでいる関数がなければ、移る先もない
  await expect(counts(page)).toContainText("Log を呼んでいる関数 0");
  await expect(counts(page).getByRole("link")).toHaveCount(0);
});

test("FUN-01。幅 1440 の画面で開くと、選んだ関数と、呼ばれる側の列まで見える", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await answerAll(page);
  await page.goto(functionHash(chosen(placeOrder)));
  const functions = sampleFunctionMap(servicePath, placeOrder).functions ?? [];

  const near = functions.filter(({ depth }) => depth <= 0);
  await Promise.all(
    near.map(async (fn) => {
      await expect(functionBox(page, fn)).toBeInViewport({ ratio: 1 });
    }),
  );
});
