// 層に分ける配置（#67）の中ほど。長い線に中継点を置き、線の交差が少ない並びを探す
import { assignLayers, byName, fixedLayers, largest, listAt, pairsOf, valueAt } from "./layout-layers";
import type { Edge } from "./layout-layers";

// path は、線が通る箱と中継点の番号を、from から to の順に並べたもの
export type Chain = Edge & { path: number[] };

const half = 2;
const sweeps = 24;
const swapPasses = 8;
// 往復で箱と中継点を見る回数の上限。画面は描くときに配置を待つので、大きい図（Go の std と cmd で中継点が約 9 万）では往復を減らす
const work = 100_000;

// 節が nodes あるときに往復してよい回数。most を超えず、少なくとも 1 回
export function timesWithin(nodes: number, most: number) {
  return Math.min(most, Math.max(1, Math.floor(work / nodes)));
}

// i < j で values[i] > values[j] の組の数を、下から組み上げるマージソートで数える
function inversions(values: number[]) {
  let count = 0;
  let from = [...values];
  let to: number[] = [];
  for (let width = 1; width < values.length; width *= half) {
    for (let low = 0; low < values.length; low += width * half) {
      const mid = Math.min(low + width, values.length);
      const high = Math.min(low + width * half, values.length);
      let [i, j] = [low, mid];
      for (let k = low; k < high; k++) {
        if (j >= high || (i < mid && valueAt(from, i) <= valueAt(from, j))) {
          to[k] = valueAt(from, i++);
        } else {
          to[k] = valueAt(from, j++);
          count += mid - i;
        }
      }
    }
    [from, to] = [to, from];
  }
  return count;
}

// rows は、上からの順を決めた列。縦の位置は、初めの head 個だけで決める
export type Fixed = { columns: Map<string, number>; rows: string[][]; head: number };

// 番号 0 から names.length - 1 が箱で、その先が中継点
export class Layers {
  readonly names: string[];
  readonly chains: Chain[] = [];
  readonly layerOf: number[];
  readonly up: number[][];
  readonly down: number[][];
  readonly rows: number[][] = [];
  readonly position: number[] = [];
  // 多い分を「ほか N」にまとめた列がある図か。ないときは、列を決めた図でも、中継点と縦の線を線ごとに分ける
  readonly isFolded: boolean;
  // 中継点が通る、箱の上の横の道。0 がいちばん下
  readonly lanes = new Map<number, number>();
  // 順を決めた列で、head 個より下の箱と、そのすぐ上の箱。上から順に並ぶ
  readonly tails = new Map<number, number>();
  // 前の列へ進まない線（同じ列どうし、戻る線、自分への線）。列を決めた図にだけある
  readonly turns: Array<[number, number]> = [];
  private readonly sharedRelays = new Map<string, number>();
  private readonly pinned = new Map<number, number[]>();

  // fixed があれば、箱を columns の列に置く。なければ、線の向きで列を決める
  constructor(names: string[], edges: Edge[], fixed?: Fixed) {
    this.names = names.toSorted(byName);
    this.isFolded = (fixed?.rows ?? []).length > 0;
    let pairs = pairsOf(this.names, edges);
    if (fixed === undefined) {
      pairs = pairs.filter(([from, to]) => from !== to);
      this.layerOf = assignLayers(this.names.length, pairs);
    } else {
      const layers = fixedLayers(this.names, pairs, fixed.columns);
      this.layerOf = layers.layer;
      pairs = layers.pairs;
      this.turns = layers.turns;
    }
    this.up = this.names.map(() => []);
    this.down = this.names.map(() => []);
    for (const [from, to] of pairs) {
      this.addChain(from, to);
    }
    this.rows = Array.from({ length: largest(this.layerOf) + 1 }, () => []);
    for (const [node, layer] of this.layerOf.entries()) {
      this.position.push(listAt(this.rows, layer).push(node) - 1);
    }
    this.assignLanes();
    this.pin(fixed);
    this.reduceCrossings();
  }

  private pin(fixed: Fixed | undefined) {
    for (const [layer, row] of this.rows.entries()) {
      this.setRow(layer, row);
    }
    const index = new Map(this.names.map((name, i) => [name, i]));
    for (const row of fixed?.rows ?? []) {
      const nodes = row.map((name) => index.get(name) ?? 0);
      const layer = valueAt(this.layerOf, valueAt(nodes, 0));
      this.pinned.set(layer, nodes);
      this.setRow(layer, listAt(this.rows, layer));
      const head = fixed?.head ?? 0;
      for (const [i, node] of nodes.slice(head).entries()) {
        this.tails.set(node, valueAt(nodes, head + i - 1));
      }
    }
  }

  isRelay(node: number) {
    return node >= this.names.length;
  }

  private addChain(from: number, to: number) {
    const path = [from];
    for (let l = valueAt(this.layerOf, from) + 1; l < valueAt(this.layerOf, to); l++) {
      path.push(this.relayAt(l, to));
    }
    path.push(to);
    for (const [i, node] of path.slice(1).entries()) {
      const before = valueAt(path, i);
      // 中継点を分け合う線では、同じ組が何度も出る
      if (!listAt(this.down, before).includes(node)) {
        listAt(this.down, before).push(node);
        listAt(this.up, node).push(before);
      }
    }
    this.chains.push({ from: this.names[from] ?? "", to: this.names[to] ?? "", path });
  }

  // まとめた図では、行き先が同じ線は中継点を分け合う。線ごとに置くと、列を開いたときに中継点が数千になり、箱が下へ押し出される
  private relayAt(layer: number, to: number) {
    const key = `${layer} ${to}`;
    const shared = this.isFolded ? this.sharedRelays.get(key) : undefined;
    if (shared !== undefined) {
      return shared;
    }
    const relay = this.layerOf.push(layer) - 1;
    this.up.push([]);
    this.down.push([]);
    this.sharedRelays.set(key, relay);
    return relay;
  }

  // 同じ行き先の中継点は、どの層でも同じ道に置き、線をまっすぐにする。層が重ならない行き先どうしは、道を分け合う
  private assignLanes() {
    if (!this.isFolded) {
      return;
    }
    const byTarget = new Map<number, Set<number>>();
    for (const { path } of this.chains) {
      const relays = byTarget.get(path.at(-1) ?? 0) ?? new Set();
      byTarget.set(path.at(-1) ?? 0, new Set([...relays, ...path.slice(1, -1)]));
    }
    const used: Array<Set<number>> = [];
    for (const relays of [...byTarget.values()].toSorted((x, y) => x.size - y.size)) {
      const layers = [...relays].map((relay) => valueAt(this.layerOf, relay));
      const free = used.findIndex((lane) => layers.every((layer) => !lane.has(layer)));
      const lane = free === -1 ? used.length : free;
      used[lane] = new Set([...(used[lane] ?? []), ...layers]);
      for (const relay of relays) {
        this.lanes.set(relay, lane);
      }
    }
  }

  private at(node: number) {
    return valueAt(this.position, node);
  }

  // 線を出る位置の順に並べると、行き先の位置が逆に並んだ組が交わる。その組をマージソートで数える
  private crossings() {
    let total = 0;
    for (const row of this.rows) {
      const targets = row
        .flatMap((x) => listAt(this.down, x).map((y) => [this.at(x), this.at(y)] as const))
        .toSorted(([a0, a1], [b0, b1]) => a0 - b0 || a1 - b1)
        .map(([, to]) => to);
      total += inversions(targets);
    }
    return total;
  }

  // a を b のすぐ上に置いたときに、a と b の線どうしが交わる数
  private pairCrossings(a: number, b: number) {
    return this.sideCrossings(this.up, a, b) + this.sideCrossings(this.down, a, b);
  }

  private sideCrossings(sides: number[][], a: number, b: number) {
    let count = 0;
    const others = listAt(sides, b);
    for (const x of listAt(sides, a)) {
      const at = this.at(x);
      for (const y of others) {
        if (at > this.at(y)) {
          count++;
        }
      }
    }
    return count;
  }

  // まとめた図では、中継点を箱の上に置く。下に置くと、開いた分だけ線が遠回りになる
  private setRow(layer: number, sorted: number[]) {
    const boxes = this.pinned.get(layer) ?? sorted.filter((node) => !this.isRelay(node));
    const relays = sorted.filter((node) => this.lanes.has(node)).toSorted((x, y) => this.lane(y) - this.lane(x));
    const row = this.isFolded ? [...relays, ...boxes] : sorted;
    this.rows[layer] = row;
    for (const [i, node] of row.entries()) {
      this.position[node] = i;
    }
  }

  private lane(relay: number) {
    return this.lanes.get(relay) ?? 0;
  }

  private center(node: number, sides: number[][]) {
    const near = listAt(sides, node);
    if (near.length === 0) {
      return this.at(node);
    }
    let sum = 0;
    for (const n of near) {
      sum += this.at(n);
    }
    return sum / near.length;
  }

  private sortByNeighbors(layer: number, sides: number[][]) {
    const row = listAt(this.rows, layer);
    const center = new Map(row.map((node) => [node, this.center(node, sides)]));
    this.setRow(
      layer,
      row.toSorted((x, y) => (center.get(x) ?? 0) - (center.get(y) ?? 0) || this.at(x) - this.at(y)),
    );
  }

  private swapInRow(layer: number) {
    let swapped = false;
    if (this.pinned.has(layer)) {
      return swapped;
    }
    const row = listAt(this.rows, layer);
    for (let i = 0; i + 1 < row.length; i++) {
      const a = valueAt(row, i);
      const b = valueAt(row, i + 1);
      if (!this.lanes.has(a) && this.pairCrossings(a, b) > this.pairCrossings(b, a)) {
        row[i] = b;
        row[i + 1] = a;
        this.position[a] = i + 1;
        this.position[b] = i;
        swapped = true;
      }
    }
    return swapped;
  }

  private swapNeighbors(passes: number) {
    for (let pass = 0, swapped = true; swapped && pass < passes; pass++) {
      swapped = false;
      for (const layer of this.rows.keys()) {
        swapped = this.swapInRow(layer) || swapped;
      }
    }
  }

  // 隣の層の重心で上下に往復して並べ替え、交差が最も少ない並びを残す
  private reduceCrossings() {
    let best = this.rows.map((row) => [...row]);
    let fewest = this.crossings();
    const layers = [...this.rows.keys()];
    let downward = true;
    const times = timesWithin(this.layerOf.length, sweeps);
    for (let sweep = 0; sweep < times && fewest > 0; sweep++, downward = !downward) {
      const order = downward ? layers.slice(1) : layers.toReversed().slice(1);
      for (const layer of order) {
        this.sortByNeighbors(layer, downward ? this.up : this.down);
      }
      this.swapNeighbors(timesWithin(this.layerOf.length, swapPasses));
      const count = this.crossings();
      if (count < fewest) {
        fewest = count;
        best = this.rows.map((row) => [...row]);
      }
    }
    for (const [layer, row] of best.entries()) {
      this.setRow(layer, row);
    }
  }
}
