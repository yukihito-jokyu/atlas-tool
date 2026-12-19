import { expect, test } from "@playwright/test";

import { layoutLayers } from "../src/layout";
import type { Edge, Layout, Point } from "../src/layout";
import { measure } from "./layout-metrics";
import { random } from "./random";

const spacing = { width: 136, height: 56, gapX: 48, gapY: 40 };
const clean = { overlaps: 0, crossBox: 0, overlapSegments: 0, outside: 0 };
const head = 5;
const seeds = 200;
const columnCount = 4;
const mostBoxes = 9;
const edgeChance = 0.12;
// 折れない線の、点の数
const ends = 2;
const tolerance = 0.001;

function place(rows: string[][], edges: Edge[]) {
  const columns = new Map(rows.flatMap((row, c) => row.map((id): [string, number] => [id, c])));
  return layoutLayers([...columns.keys()], edges, spacing, {
    columns,
    rows: rows.filter((row) => row.length > head),
    head,
  });
}

function boxOf(layout: Layout, id: string) {
  const found = layout.boxes.find((box) => box.id === id);
  if (found === undefined) {
    throw new Error(`not placed: ${id}`);
  }
  return found;
}

function near(a: number, b: number) {
  return Math.abs(a - b) < tolerance;
}

// 点が、箱の縁の上にあるか
function onEdge(layout: Layout, id: string, point: Point | undefined) {
  const box = boxOf(layout, id);
  const [x, y] = point ?? [-1, -1];
  if (near(x, box.x) || near(x, box.x + box.width)) {
    return y > box.y && y < box.y + box.height;
  }
  return x > box.x && x < box.x + box.width && (near(y, box.y) || near(y, box.y + box.height));
}

function randomGraph(seed: number) {
  const next = random(seed);
  const rows = Array.from({ length: columnCount }, (_, c) =>
    Array.from({ length: 1 + Math.floor(next() * mostBoxes) }, (_box, i) => `c${c}-${i}`),
  );
  const all = rows.flat();
  const edges = all.flatMap((from) => all.filter(() => next() < edgeChance).map((to): Edge => ({ from, to })));
  return { rows, edges };
}

test("同じ列どうし、戻る線、自分への線を混ぜても、すべての線を、箱にも別の線にも重ねずにつなぐ", () => {
  for (let seed = 1; seed <= seeds; seed++) {
    const { rows, edges } = randomGraph(seed);
    const layout = place(rows, edges);

    expect(measure(layout, true), `seed ${seed}`).toStrictEqual(clean);
    expect(layout.lines.map(({ from, to }) => `${from} ${to}`).toSorted(), `seed ${seed}`).toStrictEqual(
      edges.map(({ from, to }) => `${from} ${to}`).toSorted(),
    );
    const loose = layout.lines.filter(
      ({ from, to, points }) => !onEdge(layout, from, points[0]) || !onEdge(layout, to, points.at(-1)),
    );
    expect(loose, `seed ${seed}`).toStrictEqual([]);
  }
});

test("前へ進まない線を足しても、箱の上下の並びと間は変わらない", () => {
  for (let seed = 1; seed <= seeds; seed++) {
    const { rows, edges } = randomGraph(seed);
    const columnOf = (id: string) => rows.findIndex((row) => row.includes(id));
    const base = place(
      rows,
      edges.filter(({ from, to }) => columnOf(from) < columnOf(to)),
    );
    const turned = place(rows, edges);
    const shifts = base.boxes.map((box) => boxOf(turned, box.id).y - box.y);

    for (const shift of shifts) {
      expect(shift, `seed ${seed}`).toBeCloseTo(shifts[0] ?? 0);
    }
  }
});

test("隣り合う箱は短い縦の線で、離れた箱は列の右を回って、戻る線は箱の上を通ってつなぐ", () => {
  const layout = place(
    [["far"], ["a", "b", "c"], ["t"]],
    [
      { from: "a", to: "b" },
      { from: "b", to: "a" },
      { from: "a", to: "c" },
      { from: "t", to: "far" },
      { from: "t", to: "b" },
      { from: "t", to: "t" },
    ],
  );
  const pointsOf = (from: string, to: string) =>
    layout.lines.find((line) => line.from === from && line.to === to)?.points ?? [];
  const right = (id: string) => boxOf(layout, id).x + spacing.width;

  const [down, up] = [pointsOf("a", "b"), pointsOf("b", "a")];
  expect([down.length, up.length]).toStrictEqual([ends, ends]);
  expect(down[0]?.[0]).not.toBe(up[0]?.[0]);

  const around = pointsOf("a", "c");
  expect(Math.max(...around.map(([x]) => x))).toBeGreaterThan(right("a"));
  expect(around.at(-1)?.[0]).toBe(right("c"));

  expect(pointsOf("t", "b")[0]?.[0]).toBe(boxOf(layout, "t").x);
  const highest = Math.min(...layout.boxes.map((box) => box.y));
  expect(Math.min(...pointsOf("t", "far").map(([, y]) => y))).toBeLessThan(highest);

  expect(Math.max(...pointsOf("t", "t").map(([x]) => x))).toBeGreaterThan(right("t"));
  expect(measure(layout)).toStrictEqual(clean);
});
