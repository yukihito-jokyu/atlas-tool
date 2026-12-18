// 層に分ける配置（#67）の後半。縦の位置を決め、層の間の溝に縦の線の道を割り当て、直角の折れ線にする
import { Layers, listAt, valueAt } from "./layout-order";
import type { Edge } from "./layout-order";

export type { Edge } from "./layout-order";
export type Point = [number, number];
export type Box = { id: string; x: number; y: number; width: number; height: number };
export type Line = Edge & { points: Point[] };
export type Layout = { boxes: Box[]; lines: Line[]; width: number; height: number };
export type Spacing = { width: number; height: number; gapX: number; gapY: number };

type Segment = { from: number; to: number; enter: number };
type Trunk = { source: number; exit: number; enters: number[]; low: number; high: number };

const relayHeight = 16;
const trackGap = 6;
const positionSweeps = 8;
const same = 0.5;
const half = 2;
// 入口を箱の中心からずらす幅。中継点の高さの半分にして、層の中の隣の箱に届かないようにする
const entryShift = relayHeight / half;

function near(a: number, b: number) {
  return Math.abs(a - b) <= same;
}

function inside(value: number, trunk: Trunk) {
  return value > trunk.low + same && value < trunk.high - same;
}

// left を right より左の道に置いたときに、縦の線と横の線が交わる数
function trackCost(left: Trunk, right: Trunk) {
  return (inside(right.exit, left) ? 1 : 0) + left.enters.filter((y) => inside(y, right)).length;
}

function apart(x: Trunk, y: Trunk) {
  return x.high < y.low - 1 || y.high < x.low - 1;
}

// 交差が最も少ない位置へ、上から 1 つずつ差し込む
function trackOrder(trunks: Trunk[]) {
  const order: Trunk[] = [];
  for (const trunk of trunks.toSorted((x, y) => x.low - y.low || x.high - y.high)) {
    const costs = Array.from({ length: order.length + 1 }, (_, at) => {
      let cost = 0;
      for (const [i, other] of order.entries()) {
        if (!apart(other, trunk)) {
          cost += i < at ? trackCost(other, trunk) : trackCost(trunk, other);
        }
      }
      return cost;
    });
    order.splice(costs.indexOf(Math.min(...costs)), 0, trunk);
  }
  return order;
}

// 縦の範囲が重ならない幹どうしは、同じ道に置く
function assignTracks(trunks: Trunk[]) {
  const order = trackOrder(trunks);
  const tracks = new Map<number, number>();
  for (const [i, trunk] of order.entries()) {
    const before = order.slice(0, i).filter((other) => !apart(other, trunk));
    tracks.set(trunk.source, Math.max(0, ...before.map((other) => (tracks.get(other.source) ?? 0) + 1)));
  }
  return tracks;
}

// 並びを保ったまま、values とのずれの二乗和が最も小さくなる、小さい順の値（PAV）
function nondecreasing(values: number[]) {
  const blocks: Array<{ sum: number; count: number }> = [];
  for (const value of values) {
    let block = { sum: value, count: 1 };
    for (let prev = blocks.at(-1); prev && prev.sum / prev.count > block.sum / block.count; prev = blocks.at(-1)) {
      blocks.pop();
      block = { sum: prev.sum + block.sum, count: prev.count + block.count };
    }
    blocks.push(block);
  }
  return blocks.flatMap((block) => Array.from({ length: block.count }, () => block.sum / block.count));
}

class Placement {
  private readonly layers: Layers;
  private readonly spacing: Spacing;
  private readonly y: number[] = [];
  private readonly lineY = new Map<number, number>();
  private readonly segments: Segment[][];
  private readonly xs: number[] = [0];
  private readonly tracks: Array<Map<number, number>>;

  constructor(layers: Layers, spacing: Spacing) {
    this.layers = layers;
    this.spacing = spacing;
    this.segments = layers.rows.map(() => []);
    this.placeVertically();
    this.routeSegments();
    this.tracks = this.segments.map((gap) => assignTracks(this.trunks(gap)));
    for (const gap of this.tracks) {
      const lanes = Math.max(spacing.gapX, (this.trackCount(gap) + 1) * trackGap);
      this.xs.push((this.xs.at(-1) ?? 0) + spacing.width + lanes);
    }
  }

  layout(): Layout {
    const { width, height } = this.spacing;
    const boxes = this.layers.names.map((id, node) => ({
      id,
      x: this.left(valueAt(this.layers.layerOf, node)),
      y: this.at(node) - height / half,
      width,
      height,
    }));
    const lines = this.layers.chains.map((chain) => ({
      from: chain.from,
      to: chain.to,
      points: this.points(chain.path),
    }));
    const last = this.layers.rows.length - 1;
    return {
      boxes,
      lines,
      width: last < 0 ? 0 : this.left(last) + width,
      // 層を飛ばす線は、いちばん下の箱より下の中継点を通ることがある
      height: Math.max(0, ...this.layers.layerOf.map((_, node) => this.at(node) + this.height(node) / half)),
    };
  }

  private at(node: number) {
    return valueAt(this.y, node);
  }

  private left(layer: number) {
    return valueAt(this.xs, layer);
  }

  private height(node: number) {
    return this.layers.isRelay(node) ? relayHeight : this.spacing.height;
  }

  private exit(node: number) {
    return this.lineY.get(node) ?? this.at(node);
  }

  private trackCount(gap: Map<number, number>) {
    return Math.max(-1, ...gap.values()) + 1;
  }

  private trackX(layer: number, source: number) {
    const start = this.left(layer) + this.spacing.width;
    const gap = this.tracks[layer] ?? new Map<number, number>();
    const step = (this.left(layer + 1) - start) / (this.trackCount(gap) + 1);
    return start + ((gap.get(source) ?? 0) + 1) * step;
  }

  // 並びと間隔を保つ中で、want に最も近い位置に置く
  private place(row: number[], want: number[]) {
    const offsets: number[] = [];
    for (const [i, node] of row.entries()) {
      const before = row[i - 1];
      const step = before === undefined ? 0 : (this.height(before) + this.height(node)) / half + this.spacing.gapY;
      offsets.push((offsets.at(-1) ?? 0) + step);
    }
    const placed = nondecreasing(want.map((value, i) => value - valueAt(offsets, i)));
    for (const [i, node] of row.entries()) {
      this.y[node] = valueAt(placed, i) + valueAt(offsets, i);
    }
  }

  private center(node: number, first: number[][], second: number[][]) {
    const sides = listAt(first, node).length > 0 ? listAt(first, node) : listAt(second, node);
    if (sides.length === 0) {
      return this.at(node);
    }
    let sum = 0;
    for (const n of sides) {
      sum += this.at(n);
    }
    return sum / sides.length;
  }

  // 隣の層の重心へ寄せる。上下に往復する
  private placeVertically() {
    const { rows, up, down } = this.layers;
    for (const row of rows) {
      this.place(
        row,
        row.map(() => 0),
      );
    }
    let downward = true;
    for (let sweep = 0; sweep < positionSweeps; sweep++, downward = !downward) {
      const [first, second] = downward ? [up, down] : [down, up];
      for (const row of downward ? rows : rows.toReversed()) {
        this.place(
          row,
          row.map((node) => this.center(node, first, second)),
        );
      }
    }
    const top = Math.min(0, ...this.layers.layerOf.map((_, node) => this.at(node) - this.height(node) / half));
    for (const node of this.layers.layerOf.keys()) {
      this.y[node] = this.at(node) - top;
    }
  }

  // 別の箱の出口と同じ高さに入ると、2 本の線が同じ線分に乗るので、入口を少しずらす
  private enterAt(from: number, to: number, exits: number[]) {
    const center = this.at(to);
    const free = (value: number) => !exits.some((exit) => near(exit, value));
    if (near(this.exit(from), center) || free(center)) {
      return center;
    }
    return free(center + entryShift) ? center + entryShift : center - entryShift;
  }

  private gapsOfChains() {
    const byGap: Array<Array<[number, number]>> = this.layers.rows.map(() => []);
    for (const { path } of this.layers.chains) {
      for (const [i, to] of path.slice(1).entries()) {
        const from = valueAt(path, i);
        byGap[valueAt(this.layers.layerOf, from)]?.push([from, to]);
      }
    }
    return byGap;
  }

  // 中継点の高さは、そこへ入る線で決まり、次の溝の出口になるので、左の溝から決める
  private routeSegments() {
    for (const [layer, pairs] of this.gapsOfChains().entries()) {
      const exits = listAt(this.layers.rows, layer).map((node) => this.exit(node));
      for (const [from, to] of pairs) {
        const enter = this.enterAt(from, to, exits);
        if (this.layers.isRelay(to)) {
          this.lineY.set(to, enter);
        }
        this.segments[layer]?.push({ from, to, enter });
      }
    }
  }

  // 出る元が同じ線は、同じ縦の線にまとめる
  private trunks(gap: Segment[]) {
    const bySource = new Map<number, Trunk>();
    for (const { from, enter } of gap) {
      const exit = this.exit(from);
      if (!near(exit, enter)) {
        const trunk = bySource.get(from) ?? { source: from, exit, enters: [], low: exit, high: exit };
        trunk.enters.push(enter);
        trunk.low = Math.min(trunk.low, enter);
        trunk.high = Math.max(trunk.high, enter);
        bySource.set(from, trunk);
      }
    }
    return [...bySource.values()];
  }

  private segmentPoints(layer: number, segment: Segment): Point[] {
    const exit = this.exit(segment.from);
    const start: Point = [this.left(layer) + this.spacing.width, exit];
    const end: Point = [this.left(layer + 1), segment.enter];
    const through: Point[] = this.layers.isRelay(segment.to)
      ? [[this.left(layer + 1) + this.spacing.width, segment.enter]]
      : [];
    if (near(exit, segment.enter)) {
      return [start, end, ...through];
    }
    const x = this.trackX(layer, segment.from);
    return [start, [x, exit], [x, segment.enter], end, ...through];
  }

  private points(path: number[]) {
    const points = path.slice(1).flatMap((to, i) => {
      const from = valueAt(path, i);
      const layer = valueAt(this.layers.layerOf, from);
      const segment = this.segments[layer]?.find((s) => s.from === from && s.to === to);
      return segment ? this.segmentPoints(layer, segment) : [];
    });
    return points.filter((point, i) => point[0] !== points[i - 1]?.[0] || point[1] !== points[i - 1]?.[1]);
  }
}

export function layoutLayers(names: string[], edges: Edge[], spacing: Spacing): Layout {
  return new Placement(new Layers(names, edges), spacing).layout();
}
