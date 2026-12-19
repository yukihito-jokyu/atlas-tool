// #67 の試作の数え方。描いた折れ線と箱から、箱の重なり、線が箱を横切る数、別々の線が同じ線分に乗る数を出す
import type { Box, Layout, Point } from "../src/layout";

const epsilon = 1e-6;
// 線の太さより短い重なりは、角の 1 点で触れるだけとして数えない
const shortest = 1e-3;

type Segment = { line: number; a: Point; b: Point; from: string; to: string };

function boxesOverlap(x: Box, y: Box) {
  return (
    x.x < y.x + y.width - epsilon &&
    y.x < x.x + x.width - epsilon &&
    x.y < y.y + y.height - epsilon &&
    y.y < x.y + x.height - epsilon
  );
}

// Liang-Barsky。箱の内側を 1px 狭めて、縁に沿う線は数えない
function crossesBox([ax, ay]: Point, [bx, by]: Point, box: Box) {
  const [x0, y0, x1, y1] = [box.x + 1, box.y + 1, box.x + box.width - 1, box.y + box.height - 1];
  const dx = bx - ax;
  const dy = by - ay;
  let low = 0;
  let high = 1;
  for (const [p, q] of [
    [-dx, ax - x0],
    [dx, x1 - ax],
    [-dy, ay - y0],
    [dy, y1 - ay],
  ] as const) {
    if (Math.abs(p) < epsilon) {
      if (q < 0) {
        return false;
      }
    } else if (p < 0) {
      low = Math.max(low, q / p);
    } else {
      high = Math.min(high, q / p);
    }
  }
  return high - low > epsilon;
}

function cross(u: readonly [number, number], v: readonly [number, number]) {
  return u[0] * v[1] - u[1] * v[0];
}

// 同じ直線の上で、長さのある部分が重なるか
function collinearOverlap(p: Point, p2: Point, q: Point, q2: Point) {
  const r = [p2[0] - p[0], p2[1] - p[1]] as const;
  const s = [q2[0] - q[0], q2[1] - q[1]] as const;
  const qp = [q[0] - p[0], q[1] - p[1]] as const;
  const length = r[0] * r[0] + r[1] * r[1];
  if (Math.abs(cross(r, s)) > epsilon || Math.abs(cross(qp, r)) > epsilon || length < epsilon) {
    return false;
  }
  const t0 = (qp[0] * r[0] + qp[1] * r[1]) / length;
  const t1 = t0 + (s[0] * r[0] + s[1] * r[1]) / length;
  return Math.min(1, Math.max(t0, t1)) - Math.max(0, Math.min(t0, t1)) > shortest;
}

function segmentsOf(layout: Layout) {
  return layout.lines.flatMap((line, i) =>
    line.points.slice(1).map((b, k): Segment => ({ line: i, a: line.points[k] ?? b, b, from: line.from, to: line.to })),
  );
}

function sharesEnd(s: Segment, t: Segment) {
  return s.from === t.from || s.from === t.to || s.to === t.from || s.to === t.to;
}

// 図の大きさの外に出た箱と折れ点の数。外に出ると、画面で切れる
function outsideOf(layout: Layout) {
  const out = (x: number, y: number) =>
    x < -epsilon || y < -epsilon || x > layout.width + epsilon || y > layout.height + epsilon;
  return (
    layout.boxes.filter((box) => out(box.x, box.y) || out(box.x + box.width, box.y + box.height)).length +
    layout.lines.flatMap((line) => line.points).filter(([x, y]) => out(x, y)).length
  );
}

// 2 本の線の、出る元と行き先のどの組にも線があるか。このときは、重なっても、つながりを読み違えない
function joins(layout: Layout) {
  const drawn = new Set(layout.lines.map((line) => `${line.from}\n${line.to}`));
  return (s: Segment, t: Segment) => drawn.has(`${s.from}\n${t.to}`) && drawn.has(`${t.from}\n${s.to}`);
}

export function measure(layout: Layout, sharesTrunks = false) {
  const segments = segmentsOf(layout);
  const joined = joins(layout);
  let overlaps = 0;
  let crossBox = 0;
  let overlapSegments = 0;
  for (const [i, box] of layout.boxes.entries()) {
    overlaps += layout.boxes.slice(i + 1).filter((other) => boxesOverlap(box, other)).length;
    const hit = segments.filter((s) => s.from !== box.id && s.to !== box.id && crossesBox(s.a, s.b, box));
    crossBox += new Set(hit.map((s) => s.line)).size;
  }
  for (const [i, s] of segments.entries()) {
    overlapSegments += segments
      .slice(i + 1)
      .filter((t) => s.line !== t.line && !sharesEnd(s, t) && collinearOverlap(s.a, s.b, t.a, t.b))
      .filter((t) => !(sharesTrunks && joined(s, t))).length;
  }
  return { overlaps, crossBox, overlapSegments, outside: outsideOf(layout) };
}
