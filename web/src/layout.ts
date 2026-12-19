// 層に分ける配置（#67）の後半。縦の位置を決め、層の間の溝に縦の線の道を割り当て、直角の折れ線にする
import { largest, listAt, valueAt } from "./layout-layers";
import type { Edge } from "./layout-layers";
import { Layers, timesWithin } from "./layout-order";
import type { Fixed } from "./layout-order";
import { assignTracks, near, same } from "./layout-tracks";
import type { Trunk } from "./layout-tracks";
import { Turns } from "./layout-turns";

export type { Edge } from "./layout-layers";
export type Point = [number, number];
export type Box = { id: string; x: number; y: number; width: number; height: number };
export type Line = Edge & { points: Point[] };
export type Layout = { boxes: Box[]; lines: Line[]; width: number; height: number };
export type Spacing = { width: number; height: number; gapX: number; gapY: number };

type Segment = { from: number; to: number; enter: number };

const relayHeight = 16;
const trackGap = 6;
const positionSweeps = 8;
const half = 2;
// まとめた図の、中継点どうしの間。上下の線が、入口をずらしても重ならない広さ
const relayGap = 8;
// 入口を箱の中心からずらす幅。中継点の高さの半分にして、層の中の隣の箱に届かないようにする
const entryShift = relayHeight / half;

// 小さい順の values で、value 以上の最初の位置
function firstAtLeast(values: number[], value: number) {
  let [low, high] = [0, values.length];
  while (low < high) {
    const mid = Math.floor((low + high) / half);
    if (valueAt(values, mid) < value) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  return low;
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
  private readonly segmentOf = new Map<number, Segment>();
  private readonly trunkOf = new Map<number, number>();
  private readonly xs: number[] = [0];
  private readonly tracks: Array<Map<number, number>>;
  private readonly trackCounts: number[];
  private readonly turns: Turns;

  constructor(layers: Layers, spacing: Spacing) {
    this.layers = layers;
    this.spacing = spacing;
    this.segments = layers.rows.map(() => []);
    this.placeVertically();
    this.routeSegments();
    const heights = this.segments.map((gap) => gap.flatMap(({ from, enter }) => [this.exit(from), enter]));
    this.turns = new Turns(layers, spacing, this.y, heights);
    this.tracks = this.segments.map((gap, i) => assignTracks([...this.trunks(gap), ...this.turns.trunks(i)]));
    this.trackCounts = this.tracks.map((gap) => largest([...gap.values()].map((track) => track + 1)));
    for (const count of this.trackCounts) {
      const lanes = Math.max(spacing.gapX, (count + 1) * trackGap);
      this.xs.push((this.xs.at(-1) ?? 0) + spacing.width + lanes);
    }
  }

  layout(): Layout {
    const { width, height } = this.spacing;
    const boxes = this.layers.names.map((id, node) => ({
      id,
      x: this.left(valueAt(this.layers.layerOf, node)),
      y: this.turns.top + this.at(node) - height / half,
      width,
      height,
    }));
    const lines = this.layers.chains.map((chain) => ({
      from: chain.from,
      to: chain.to,
      points: this.points(chain.path),
    }));
    const last = this.layers.rows.length - 1;
    // 最も右の列の箱どうしの線は、その右の溝を通る
    const right = valueAt(this.trackCounts, last) > 0 ? this.left(last + 1) : this.left(last) + width;
    const turned = this.turns.lines(
      (layer) => this.left(layer),
      (layer, id) => this.trackX(layer, id),
    );
    return {
      boxes,
      lines: [...lines, ...turned],
      width: last < 0 ? 0 : right,
      // 層を飛ばす線は、いちばん下の箱より下の中継点を通ることがある
      height: this.turns.top + largest(this.layers.layerOf.map((_, node) => this.at(node) + this.height(node) / half)),
    };
  }

  private key(from: number, to: number) {
    return from * this.layers.layerOf.length + to;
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

  private trackX(layer: number, source: number) {
    const start = this.left(layer) + this.spacing.width;
    const gap = this.tracks[layer] ?? new Map<number, number>();
    const step = (this.left(layer + 1) - start) / (valueAt(this.trackCounts, layer) + 1);
    return start + ((gap.get(this.trunkOf.get(source) ?? source) ?? 0) + 1) * step;
  }

  // 上下に並ぶ 2 つの、中心の間
  private step(above: number, below: number) {
    return (this.height(above) + this.height(below)) / half + this.spacing.gapY;
  }

  // 並びと間隔を保つ中で、want に最も近い位置に置く
  private place(row: number[], want: number[]) {
    const offsets: number[] = [];
    for (const [i, node] of row.entries()) {
      const before = row[i - 1];
      offsets.push((offsets.at(-1) ?? 0) + (before === undefined ? 0 : this.step(before, node)));
    }
    const placed = nondecreasing(want.map((value, i) => value - valueAt(offsets, i)));
    for (const [i, node] of row.entries()) {
      this.y[node] = valueAt(placed, i) + valueAt(offsets, i);
    }
  }

  // まとめた図では、箱の位置を決めてから、開いた分を下に続け、中継点を、いちばん上の箱より上に並べる。
  // 決めるときに数に入れると、開くたびに選んだ箱と前の箱が動く
  private placeRest() {
    const { lanes, tails, names } = this.layers;
    for (const [node, before] of tails) {
      this.y[node] = this.at(before) + this.step(before, node);
    }
    const boxesTop = -largest(names.map((_, node) => this.height(node) / half - this.at(node)));
    for (const [relay, lane] of lanes) {
      this.y[relay] = boxesTop - this.spacing.gapY - relayHeight / half - lane * (relayHeight + relayGap);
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

  // 隣の層の重心へ寄せる。上下に往復する。まとめた図では、線が列の下の「ほか N」に集まり、寄せると列ごとに下へずれていくので、
  // 列の中ほどをそろえるだけにする
  private placeVertically() {
    const { up, down, tails, lanes, isFolded } = this.layers;
    const rows = this.layers.rows.map((row) => row.filter((node) => !tails.has(node) && !lanes.has(node)));
    for (const row of rows) {
      this.place(
        row,
        row.map(() => 0),
      );
    }
    let downward = true;
    const times = isFolded ? 0 : timesWithin(this.layers.layerOf.length, positionSweeps);
    for (let sweep = 0; sweep < times; sweep++, downward = !downward) {
      const [first, second] = downward ? [up, down] : [down, up];
      for (const row of downward ? rows : rows.toReversed()) {
        this.place(
          row,
          row.map((node) => this.center(node, first, second)),
        );
      }
    }
    this.placeRest();
    const top = -largest(this.layers.layerOf.map((_, node) => this.height(node) / half - this.at(node)));
    for (const node of this.layers.layerOf.keys()) {
      this.y[node] = this.at(node) - top;
    }
  }

  // 別の箱の出口と同じ高さに入ると、2 本の線が同じ線分に乗るので、入口を少しずらす。exits は小さい順
  private enterAt(from: number, to: number, exits: number[]) {
    const center = this.at(to);
    const free = (value: number) => {
      const i = firstAtLeast(exits, value - same);
      return i === exits.length || !near(valueAt(exits, i), value);
    };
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
      const exits = listAt(this.layers.rows, layer)
        .map((node) => this.exit(node))
        .toSorted((a, b) => a - b);
      // 中継点を分け合う線では、同じ組が何度も出る
      for (const [key, [from, to]] of new Map(pairs.map((pair) => [this.key(...pair), pair]))) {
        const enter = this.lineY.get(to) ?? this.enterAt(from, to, exits);
        if (this.layers.isRelay(to)) {
          this.lineY.set(to, enter);
        }
        const segment = { from, to, enter };
        this.segments[layer]?.push(segment);
        this.segmentOf.set(key, segment);
      }
    }
  }

  // 出る元が同じ線は、同じ縦の線にまとめる。まとめた図では、行き先がすべて同じ箱どうしも 1 本にまとめる。
  // 開いた列の数百の箱が 1 つの箱へ向かうとき、箱ごとに縦の線を引くと、溝が画面より広くなるからである
  private trunks(gap: Segment[]) {
    if (this.layers.isFolded) {
      this.shareTrunks(gap);
    }
    const bySource = new Map<number, Trunk>();
    for (const { from, enter } of gap) {
      const exit = this.exit(from);
      if (!near(exit, enter)) {
        const source = this.trunkOf.get(from) ?? from;
        const trunk = bySource.get(source) ?? { source, exits: [], enters: [], low: exit, high: exit };
        if (!trunk.exits.includes(exit)) {
          trunk.exits.push(exit);
        }
        trunk.enters.push(enter);
        trunk.low = Math.min(trunk.low, exit, enter);
        trunk.high = Math.max(trunk.high, exit, enter);
        bySource.set(source, trunk);
      }
    }
    return [...bySource.values()];
  }

  private shareTrunks(gap: Segment[]) {
    const first = new Map<string, number>();
    for (const from of new Set(gap.map((segment) => segment.from))) {
      const targets = listAt(this.layers.down, from)
        .toSorted((a, b) => a - b)
        .join(" ");
      const shared = first.get(targets) ?? from;
      first.set(targets, shared);
      this.trunkOf.set(from, shared);
    }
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
      const segment = this.segmentOf.get(this.key(from, to));
      return segment ? this.segmentPoints(layer, segment) : [];
    });
    return points
      .filter((point, i) => point[0] !== points[i - 1]?.[0] || point[1] !== points[i - 1]?.[1])
      .map(([x, y]): Point => [x, y + this.turns.top]);
  }
}

export function layoutLayers(names: string[], edges: Edge[], spacing: Spacing, fixed?: Fixed): Layout {
  return new Placement(new Layers(names, edges, fixed), spacing).layout();
}
