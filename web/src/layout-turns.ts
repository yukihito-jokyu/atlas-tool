// 列を決めた図で、前の列へ進まない線（同じ列どうし、戻る線、自分を呼ぶ線）の道を決める（#67、#6）
// どれも行き先の右側に入る。縦の線は列の右の溝に置き、2 列以上戻る線は、すべての箱の上を通る
import { valueAt } from "./layout-layers";
import type { Layers } from "./layout-order";
import type { Trunk } from "./layout-tracks";
import type { Line, Point, Spacing } from "./layout";

type Side = "out" | "in" | "back";
// lane は、箱の上を通る道。隣の列までしか戻らないものは undefined にする
type Route = { target: number; sources: number[]; lane: number | undefined };
// 溝の中の縦の線の x を返す。id は Trunk の source
export type TrackX = (gap: number, id: number) => number;

const half = 2;
const laneGap = 8;
// いちばん上の箱の上に出す「選択中」などの文字を、上の道から離す
const labelHeight = 32;
// 箱の中心からの高さ。前へ進む線は、中心と ±8 を使うので、離れた所から順に試す
const shift = 16;
const shiftStep = 2;
const shiftTries = 6;
const shifts = Array.from({ length: shiftTries }, (_, i) => [shift + i * shiftStep, shift - i * shiftStep]).flat();
// 横の線どうしの間。空きがなければ、1px まで狭める
const clearance = 3;
// 上下に隣り合う箱をつなぐ短い線の x。左上の文字を避け、上りと下りを分ける
const downAt = 0.65;
const upAt = 0.8;

// 引数に広げないのは、値が多いと失敗するため
function rangeOf([first = 0, ...rest]: number[]) {
  let [low, high] = [first, first];
  for (const y of rest) {
    low = Math.min(low, y);
    high = Math.max(high, y);
  }
  return { low, high };
}

function isFree(used: Set<number>, y: number, space: number) {
  return Array.from({ length: space * half + 1 }, (_, i) => y - space + i).every((near) => !used.has(near));
}

export class Turns {
  // 箱を下へずらす幅
  readonly top: number;
  private readonly layers: Layers;
  private readonly spacing: Spacing;
  private readonly y: number[];
  private readonly used: Array<Set<number>>;
  private readonly sides = new Map<string, number>();
  private readonly routes = new Map<number, Route>();
  private readonly below = new Map<number, number>();

  // used は、溝ごとの、前へ進む線の横の線の高さ
  constructor(layers: Layers, spacing: Spacing, y: number[], used: number[][]) {
    this.layers = layers;
    this.spacing = spacing;
    this.y = y;
    this.used = used.map((heights) => new Set(heights.map((height) => Math.round(height))));
    for (const row of layers.rows) {
      const boxes = row.filter((node) => !layers.isRelay(node)).toSorted((a, b) => valueAt(y, a) - valueAt(y, b));
      for (const [i, node] of boxes.slice(1).entries()) {
        this.below.set(valueAt(boxes, i), node);
      }
    }
    for (const [from, to] of layers.turns) {
      if (!this.isNext(from, to)) {
        const route = this.routes.get(to) ?? { target: to, sources: [], lane: undefined };
        route.sources.push(from);
        this.routes.set(to, route);
      }
    }
    const lanes = this.assignLanes();
    this.top = lanes === 0 ? 0 : labelHeight + lanes * laneGap;
  }

  // 溝の縦の線。行き先が同じ線は、1 本にまとめる
  trunks(gap: number): Trunk[] {
    return [...this.routes.values()].flatMap((route) => this.trunksOf(route, gap));
  }

  lines(left: (layer: number) => number, trackX: TrackX): Line[] {
    const { names, turns } = this.layers;
    return turns.map(([from, to]) => ({
      from: names[from] ?? "",
      to: names[to] ?? "",
      points: this.points([from, to], left, trackX).map(([x, y]): Point => [x, y + this.top]),
    }));
  }

  private layer(node: number) {
    return valueAt(this.layers.layerOf, node);
  }

  // 同じ列の、すぐ上かすぐ下の箱か
  private isNext(from: number, to: number) {
    return this.below.get(from) === to || this.below.get(to) === from;
  }

  // 列の範囲が重ならない行き先どうしは、道を分け合う
  private assignLanes() {
    const ends: number[] = [];
    const far = [...this.routes.values()]
      .map((route) => ({ route, first: this.layer(route.target), last: this.riserGaps(route).at(-1) ?? 0 }))
      .filter(({ first, last }) => last > first)
      .toSorted((a, b) => a.first - b.first || a.last - b.last);
    for (const { route, first, last } of far) {
      const free = ends.findIndex((end) => end < first);
      route.lane = free === -1 ? ends.length : free;
      ends[route.lane] = last;
    }
    return ends.length;
  }

  // 箱の上へ出る線が使う溝。小さい順
  private riserGaps({ target, sources }: Route) {
    const gaps = sources.map((from) => this.layer(from) - 1).filter((gap) => gap > this.layer(target));
    return [...new Set(gaps)].toSorted((a, b) => a - b);
  }

  private laneY(lane: number) {
    return -labelHeight - lane * laneGap;
  }

  private id(target: number) {
    return -target - 1;
  }

  private trunksOf(route: Route, gap: number): Trunk[] {
    const { target, sources, lane } = route;
    const lanes = lane === undefined ? [] : [this.laneY(lane)];
    const backs = sources.filter((from) => this.layer(from) === gap + 1).map((from) => this.sideY(from, "back"));
    const home = this.layer(target) === gap;
    if (!home && (gap < this.layer(target) || backs.length === 0)) {
      return [];
    }
    const outs = home ? sources.filter((from) => this.layer(from) === gap).map((from) => this.sideY(from, "out")) : [];
    const exits = home ? [this.sideY(target, "in"), ...outs] : [];
    const ys = [...exits, ...backs, ...lanes];
    return [{ source: this.id(target), exits, enters: backs, ...rangeOf(ys) }];
  }

  // 溝の中で、ほかの横の線と同じ高さにならない、箱の縁の高さ
  private sideY(node: number, side: Side) {
    const key = `${side} ${node}`;
    const known = this.sides.get(key);
    if (known !== undefined) {
      return known;
    }
    const used = this.used[this.layer(node) - (side === "back" ? 1 : 0)] ?? new Set<number>();
    const sign = side === "in" ? -1 : 1;
    const heights = [sign, -sign].flatMap((s) => shifts.map((by) => Math.round(valueAt(this.y, node) + s * by)));
    const y =
      heights.find((height) => isFree(used, height, clearance)) ??
      heights.find((height) => isFree(used, height, 1)) ??
      valueAt(heights, 0);
    used.add(y);
    this.sides.set(key, y);
    return y;
  }

  private points([from, to]: [number, number], left: (layer: number) => number, trackX: TrackX): Point[] {
    const column = left(this.layer(to));
    if (this.isNext(from, to)) {
      const down = this.below.get(from) === to;
      const x = column + this.spacing.width * (down ? downAt : upAt);
      const edge = ((down ? 1 : -1) * this.spacing.height) / half;
      return [
        [x, valueAt(this.y, from) + edge],
        [x, valueAt(this.y, to) - edge],
      ];
    }
    const [source, target] = [this.layer(from), this.layer(to)];
    const same = source === target;
    const x = trackX(target, this.id(to));
    const exit = this.sideY(from, same ? "out" : "back");
    const enter = this.sideY(to, "in");
    const start: Point = [left(source) + (same ? this.spacing.width : 0), exit];
    const end: Point[] = [
      [x, enter],
      [column + this.spacing.width, enter],
    ];
    if (source - target <= 1) {
      return [start, [x, exit], ...end];
    }
    const riser = trackX(source - 1, this.id(to));
    const lane = this.laneY(this.routes.get(to)?.lane ?? 0);
    return [start, [riser, exit], [riser, lane], [x, lane], ...end];
  }
}
