import { expect, test } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import goStdCmd from "./go-std-cmd.json" with { type: "json" };
import { layoutLayers } from "../src/layout";
import type { Edge, Layout } from "../src/layout";
import { measure } from "./layout-metrics";

const spacing = { width: 136, height: 56, gapX: 48, gapY: 40 };
const clean = { overlaps: 0, crossBox: 0, overlapSegments: 0, outside: 0 };
const fewestBoxes = 4;
const moreBoxes = 36;
const edgeChance = 0.12;
const seeds = 200;
const manyLines = 12;
const nameDigits = 2;
// NFR-01。防ぎたいのは桁違いの遅さで、直す前は 4 分でも終わらなかった。単独なら 0.3〜0.5 秒だが、
// ほかのテストと並んで動くと数倍になるので、上限は 5 秒にする
const largeLimitMs = 5000;
// 1 つの溝で、交差の少ない位置を探す縦の線の数（layout.ts の searchedTrunks）を超える数
const manyTrunks = 210;
// 線形合同法の係数。決まった種から、毎回同じ図を作る
const multiplier = 1_103_515_245;
const increment = 12_345;
const modulus = 2_147_483_648;

const sample = {
  names: expected.packages.map((pkg) => pkg.path),
  edges: expected.packages.flatMap((pkg) => pkg.imports.map((to) => ({ from: pkg.path, to }))),
};

function columns(layout: Layout) {
  const xs = [...new Set(layout.boxes.map((box) => box.x))].toSorted((a, b) => a - b);
  return xs.map((x) =>
    layout.boxes
      .filter((box) => box.x === x)
      .toSorted((a, b) => a.y - b.y)
      .map((box) => box.id),
  );
}

function random(seed: number) {
  let state = seed;
  return () => {
    state = (state * multiplier + increment) % modulus;
    return state / modulus;
  };
}

function numbered(prefix: string, count: number) {
  return Array.from({ length: count }, (_, i) => `${prefix}${String(i).padStart(nameDigits, "0")}`);
}

function randomGraph(seed: number) {
  const next = random(seed);
  const names = numbered("p", fewestBoxes + Math.floor(next() * moreBoxes));
  const edges: Edge[] = [];
  for (const [i, from] of names.entries()) {
    for (const to of names.slice(i + 1)) {
      if (next() < edgeChance) {
        edges.push({ from, to });
      }
    }
  }
  return { names, edges };
}

test("サンプルのパッケージの図は、import の向きに層を分け、箱も線も重ならない", () => {
  const layout = layoutLayers(sample.names, sample.edges, spacing);

  expect(columns(layout)).toStrictEqual([
    ["shop-api/cmd/api"],
    ["shop-api/internal/handler"],
    ["shop-api/internal/auth", "shop-api/internal/order"],
    ["shop-api/internal/model", "shop-api/internal/db", "shop-api/internal/payment"],
  ]);
  expect(layout.lines.map((line) => `${line.from} > ${line.to}`).toSorted()).toStrictEqual(
    sample.edges.map((edge) => `${edge.from} > ${edge.to}`).toSorted(),
  );
  expect(measure(layout)).toStrictEqual(clean);
});

test("並べる前の順が違っても、同じ配置になる", () => {
  const layout = layoutLayers(sample.names, sample.edges, spacing);

  expect(layoutLayers(sample.names.toReversed(), sample.edges.toReversed(), spacing)).toStrictEqual(layout);
});

test("層を飛ばす線は、中の層で箱の間を通る", () => {
  const edges = [
    { from: "a", to: "b" },
    { from: "b", to: "c" },
    { from: "a", to: "c" },
    { from: "x", to: "c" },
  ];
  const layout = layoutLayers(["a", "b", "c", "x"], edges, spacing);

  expect(columns(layout)).toStrictEqual([["a"], ["b", "x"], ["c"]]);
  expect(measure(layout)).toStrictEqual(clean);
});

// MAP-06。ファイルの図は、列を選んだものから何段目かで決める。同じ列どうしの線と戻る線は、まだ描かない（#6）
test("列を決めた図では、決めた列に箱を置き、左から右へ進む線だけを描く", () => {
  // 3 段目の far と、1 段目の near の間には、箱のない列が 1 つある
  const farColumn = -3;
  const columnsOf = new Map([
    ["far", farColumn],
    ["near", -1],
    ["test", -1],
    ["selected", 0],
    ["used", 1],
  ]);
  const edges = [
    { from: "far", to: "near" },
    { from: "far", to: "selected" },
    { from: "near", to: "selected" },
    { from: "test", to: "selected" },
    { from: "selected", to: "used" },
    { from: "near", to: "test" },
    { from: "used", to: "far" },
  ];
  const layout = layoutLayers([...columnsOf.keys()], edges, spacing, { columns: columnsOf, last: new Set() });

  const xs = new Map(layout.boxes.map((box) => [box.id, box.x]));
  const step = (xs.get("selected") ?? 0) - (xs.get("near") ?? 0);
  expect(step).toBeGreaterThan(0);
  expect(xs.get("near")).toBe(xs.get("test"));
  expect((xs.get("near") ?? 0) - (xs.get("far") ?? 0)).toBe(step * (farColumn + 1) * -1);
  expect((xs.get("used") ?? 0) - (xs.get("selected") ?? 0)).toBe(step);
  expect(layout.lines.map((line) => `${line.from} > ${line.to}`).toSorted()).toStrictEqual([
    "far > near",
    "far > selected",
    "near > selected",
    "selected > used",
    "test > selected",
  ]);
  expect(measure(layout)).toStrictEqual(clean);
});

test("いちばん下の箱より下を通る線も、図の大きさに入る", () => {
  const edges = [
    { from: "s1", to: "s2" },
    { from: "s2", to: "s3" },
    { from: "s3", to: "s4" },
    { from: "s4", to: "t" },
    { from: "s1", to: "t" },
    { from: "s2", to: "t" },
    { from: "s3", to: "t" },
  ];

  expect(measure(layoutLayers(["s1", "s2", "s3", "s4", "t"], edges, spacing))).toStrictEqual(clean);
});

test("たくさんの線が 1 つの箱に出入りしても、重ならない", () => {
  const many = numbered("m", manyLines);
  const edges = [
    ...many.map((to) => ({ from: "hub", to })),
    ...many.map((from) => ({ from, to: "sink" })),
    { from: "hub", to: "sink" },
  ];
  const layout = layoutLayers(["hub", "sink", ...many], edges, spacing);

  expect(measure(layout)).toStrictEqual(clean);
});

test("いろいろな形の図で、箱の重なりと、線が箱を横切ることと、線が同じ線分に乗ることがない", () => {
  for (let seed = 1; seed <= seeds; seed++) {
    const { names, edges } = randomGraph(seed);

    expect(measure(layoutLayers(names, edges, spacing)), `seed ${seed}`).toStrictEqual(clean);
  }
});

test("1 つの溝に縦の線が多く、交差の少ない位置を探さないときも、重ならない", () => {
  const sources = numbered("s", manyTrunks);
  const targets = numbered("t", manyTrunks);
  const edges = sources.flatMap((from, i) => [
    { from, to: targets[i] ?? "" },
    { from, to: targets[(i + 1) % manyTrunks] ?? "" },
  ]);

  expect(measure(layoutLayers([...sources, ...targets], edges, spacing))).toStrictEqual(clean);
});

// go-std-cmd.json は、Go 1.27.3 の `go list -f '{{.ImportPath}}{{range .Imports}} {{.}}{{end}}' std cmd` から、
// 名前と、その中の import を names の番号にしたもの
test("NFR-01。Go の std と cmd の import でも、すぐに配置を終える", () => {
  const { names } = goStdCmd;
  const edges = goStdCmd.imports.flatMap((imports, from) =>
    imports.map((to) => ({ from: names[from] ?? "", to: names[to] ?? "" })),
  );

  const start = performance.now();
  const layout = layoutLayers(names, edges, spacing);
  const elapsed = performance.now() - start;

  expect(layout.boxes).toHaveLength(names.length);
  expect(layout.lines).toHaveLength(edges.length);
  expect(elapsed).toBeLessThan(largeLimitMs);
  // 往復の回数を減らしても、同じ入力からは同じ配置になる（MAP-13）
  expect(layoutLayers(names.toReversed(), edges.toReversed(), spacing)).toStrictEqual(layout);
});
