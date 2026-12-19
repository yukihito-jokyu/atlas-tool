import { expect, test } from "@playwright/test";

import { layoutLayers } from "../src/layout";
import type { Edge, Layout } from "../src/layout";
import { measure } from "./layout-metrics";
import { random } from "./random";

const spacing = { width: 136, height: 56, gapX: 48, gapY: 40 };
const clean = { overlaps: 0, crossBox: 0, overlapSegments: 0, outside: 0 };
const head = 5;
const many = 300;
const digits = 3;
const farColumn = -2;
// 箱 1 列と、箱の間の溝を足した幅
const column = spacing.width + spacing.gapX;

function numbered(prefix: string, count: number) {
  return Array.from({ length: count }, (_, i) => `${prefix}${String(i).padStart(digits, "0")}`);
}

function boxOf(layout: Layout, id: string) {
  const found = layout.boxes.find((box) => box.id === id);
  if (found === undefined) {
    throw new Error(`not placed: ${id}`);
  }
  return found;
}

// 左の列の far は左端の列にあり、users を飛ばして t につながる線も持つ
function graph(users: string[], farTo: string) {
  const columns = new Map([
    ["t", 0],
    ["used", 1],
    ["far", farColumn],
    ...users.map((id): [string, number] => [id, -1]),
  ]);
  const edges: Edge[] = [
    ...users.map((from) => ({ from, to: "t" })),
    { from: "far", to: farTo },
    { from: "far", to: "t" },
    { from: "t", to: "used" },
  ];
  return layoutLayers([...columns.keys()], edges, spacing, { columns, rows: [users], head });
}

test("順を決めた列は、線の交差に依らず、決めた順に上から並べる", () => {
  const users = ["z", "c", "a", "y", "b", "x"];
  const layout = graph(users, "x");

  const ys = users.map((id) => boxOf(layout, id).y);
  expect(ys).toStrictEqual(ys.toSorted((a, b) => a - b));
  expect(measure(layout)).toStrictEqual(clean);
});

test("MAP-06。列を下に伸ばしても、初めの箱とほかの列の箱は動かない", () => {
  const folded = graph([...numbered("u", head - 1), "more"], "more");
  const opened = graph(numbered("u", many), "u200");

  for (const id of [...numbered("u", head - 1), "t", "used", "far"]) {
    expect(boxOf(opened, id), id).toStrictEqual(boxOf(folded, id));
  }
  expect(boxOf(opened, "u004").y).toBe(boxOf(folded, "more").y);
});

const seeds = 100;
const straight = 0.5;
const columnCount = 6;
const mostBoxes = 12;
const edgeChance = 0.2;

// 列は 6 つで、5 つを超える列は順を決める。列を飛ばす線も、乱数で引く
function randomColumns(seed: number) {
  const next = random(seed);
  const rows = Array.from({ length: columnCount }, (_, c) => numbered(`c${c}-`, 1 + Math.floor(next() * mostBoxes)));
  const edges = rows.flatMap((row, c) =>
    row.flatMap((from) =>
      rows
        .slice(c + 1)
        .flat()
        .filter(() => next() < edgeChance)
        .map((to): Edge => ({ from, to })),
    ),
  );
  const columns = new Map(rows.flatMap((row, c) => row.map((id): [string, number] => [id, c])));
  return layoutLayers([...columns.keys()], edges, spacing, {
    columns,
    rows: rows.filter((row) => row.length > head),
    head,
  });
}

test("列を決めた、いろいろな形の図でも、箱も線も重ならず、どの線もつながっている", () => {
  for (let seed = 1; seed <= seeds; seed++) {
    const layout = randomColumns(seed);

    expect(measure(layout, true), `seed ${seed}`).toStrictEqual(clean);
    // 折れ線は、縦か横にだけ進む。0.5px までのずれは、配置がまっすぐな線とみなす
    const slanted = layout.lines.filter((line) =>
      line.points.slice(1).some(([x, y], i) => {
        const [px, py] = line.points[i] ?? [x, y];
        return Math.min(Math.abs(x - px), Math.abs(y - py)) > straight;
      }),
    );
    expect(slanted, `seed ${seed}`).toStrictEqual([]);
  }
});

test("MAP-06。列を飛ばす線が多くても、箱を下へ大きく押し出さない", () => {
  const [far, near] = [numbered("f", many), numbered("n", many)];
  const columns = new Map([
    ["t", 0],
    ...near.map((id): [string, number] => [id, -1]),
    ["middle", farColumn],
    ...far.map((id): [string, number] => [id, farColumn - 1]),
  ]);
  const edges = far.flatMap((from) => [
    { from, to: "n000" },
    { from, to: "n001" },
    { from, to: "middle" },
  ]);
  const layout = layoutLayers([...columns.keys()], edges, spacing, { columns, rows: [far, near], head });

  expect(boxOf(layout, "middle").y).toBeLessThan(head * (spacing.height + spacing.gapY));
  expect(boxOf(layout, "middle").x - boxOf(layout, "f000").x).toBe(column);
  expect(measure(layout, true)).toStrictEqual(clean);
});

test("NFR-01。300 の箱が 1 つの箱へ向かっても、溝は広がらず、箱も線も重ならない", () => {
  const layout = graph(numbered("u", many), "u200");

  expect(boxOf(layout, "t").x - boxOf(layout, "u000").x).toBe(column);
  expect(measure(layout)).toStrictEqual(clean);
});
