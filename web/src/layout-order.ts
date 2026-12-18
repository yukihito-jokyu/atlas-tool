// 層に分ける配置（#67）の前半。箱を層に割り当て、長い線に中継点を置き、線の交差が少ない並びを探す
export type Edge = { from: string; to: string };

// path は、線が通る箱と中継点の番号を、from から to の順に並べたもの
export type Chain = Edge & { path: number[] };

const sweeps = 24;
const swapPasses = 8;

export function valueAt(values: number[], i: number) {
  return values[i] ?? 0;
}

export function listAt(lists: number[][], i: number) {
  return lists[i] ?? [];
}

function byName(x: string, y: string) {
  if (x === y) {
    return 0;
  }
  return x < y ? -1 : 1;
}

// 同じ結果からいつも同じ配置にするため、名前の順に並べ直す（MAP-13）。同じ組と、自分への線は除く
function pairsOf(names: string[], edges: Edge[]) {
  const index = new Map(names.map((name, i) => [name, i]));
  const keys = new Set<string>();
  const pairs: Array<[number, number]> = [];
  for (const edge of edges.toSorted((x, y) => byName(x.from, y.from) || byName(x.to, y.to))) {
    const from = index.get(edge.from) ?? -1;
    const to = index.get(edge.to) ?? -1;
    const key = `${from} ${to}`;
    if (from >= 0 && to >= 0 && from !== to && !keys.has(key)) {
      keys.add(key);
      pairs.push([from, to]);
    }
  }
  return pairs;
}

// 最も長い道で層を決める。Go のパッケージの import は循環しないので、輪はないものとする
function longestPaths(count: number, pairs: Array<[number, number]>) {
  const layer: number[] = Array.from({ length: count }, () => 0);
  const remaining: number[] = Array.from({ length: count }, () => 0);
  const outgoing: number[][] = Array.from({ length: count }, () => []);
  for (const [from, to] of pairs) {
    remaining[to] = valueAt(remaining, to) + 1;
    listAt(outgoing, from).push(to);
  }
  const sources = remaining.flatMap((n, i) => (n === 0 ? [i] : []));
  const queue = [...sources];
  for (const node of queue) {
    for (const next of listAt(outgoing, node)) {
      layer[next] = Math.max(valueAt(layer, next), valueAt(layer, node) + 1);
      remaining[next] = valueAt(remaining, next) - 1;
      if (remaining[next] === 0) {
        queue.push(next);
      }
    }
  }
  return { layer, sources, outgoing };
}

// 入る線のない箱は、行き先の直前の層へ寄せて線を短くする
function assignLayers(count: number, pairs: Array<[number, number]>) {
  const { layer, sources, outgoing } = longestPaths(count, pairs);
  for (const node of sources) {
    const targets = listAt(outgoing, node);
    if (targets.length > 0) {
      layer[node] = Math.min(...targets.map((next) => valueAt(layer, next))) - 1;
    }
  }
  const first = Math.min(0, ...layer);
  return layer.map((l) => l - first);
}

// 番号 0 から names.length - 1 が箱で、その先が中継点
export class Layers {
  readonly names: string[];
  readonly chains: Chain[] = [];
  readonly layerOf: number[];
  readonly up: number[][];
  readonly down: number[][];
  readonly rows: number[][] = [];
  readonly position: number[] = [];

  constructor(names: string[], edges: Edge[]) {
    this.names = names.toSorted(byName);
    const pairs = pairsOf(this.names, edges);
    this.layerOf = assignLayers(this.names.length, pairs);
    this.up = this.names.map(() => []);
    this.down = this.names.map(() => []);
    for (const [from, to] of pairs) {
      this.addChain(from, to);
    }
    this.rows = Array.from({ length: Math.max(0, ...this.layerOf) + 1 }, () => []);
    for (const [node, layer] of this.layerOf.entries()) {
      this.position.push(listAt(this.rows, layer).push(node) - 1);
    }
    this.reduceCrossings();
  }

  isRelay(node: number) {
    return node >= this.names.length;
  }

  private addChain(from: number, to: number) {
    const path = [from];
    for (let l = valueAt(this.layerOf, from) + 1; l < valueAt(this.layerOf, to); l++) {
      path.push(this.layerOf.push(l) - 1);
      this.up.push([]);
      this.down.push([]);
    }
    path.push(to);
    for (const [i, node] of path.slice(1).entries()) {
      listAt(this.down, valueAt(path, i)).push(node);
      listAt(this.up, node).push(valueAt(path, i));
    }
    this.chains.push({ from: this.names[from] ?? "", to: this.names[to] ?? "", path });
  }

  private at(node: number) {
    return valueAt(this.position, node);
  }

  private crossings() {
    let total = 0;
    for (const row of this.rows) {
      const lines = row.flatMap((x) => listAt(this.down, x).map((y) => [this.at(x), this.at(y)] as const));
      for (const [i, [a0, a1]] of lines.entries()) {
        total += lines.slice(i + 1).filter(([b0, b1]) => (a0 - b0) * (a1 - b1) < 0).length;
      }
    }
    return total;
  }

  // a を b のすぐ上に置いたときに、a と b の線どうしが交わる数
  private pairCrossings(a: number, b: number) {
    let count = 0;
    for (const sides of [this.up, this.down]) {
      for (const x of listAt(sides, a)) {
        count += listAt(sides, b).filter((y) => this.at(x) > this.at(y)).length;
      }
    }
    return count;
  }

  private setRow(layer: number, row: number[]) {
    this.rows[layer] = row;
    for (const [i, node] of row.entries()) {
      this.position[node] = i;
    }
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
    for (let i = 0; i + 1 < listAt(this.rows, layer).length; i++) {
      const row = listAt(this.rows, layer);
      const [a, b] = [valueAt(row, i), valueAt(row, i + 1)];
      if (this.pairCrossings(a, b) > this.pairCrossings(b, a)) {
        this.setRow(layer, row.with(i, b).with(i + 1, a));
        swapped = true;
      }
    }
    return swapped;
  }

  private swapNeighbors() {
    for (let pass = 0, swapped = true; swapped && pass < swapPasses; pass++) {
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
    for (let sweep = 0; sweep < sweeps && fewest > 0; sweep++, downward = !downward) {
      const order = downward ? layers.slice(1) : layers.toReversed().slice(1);
      for (const layer of order) {
        this.sortByNeighbors(layer, downward ? this.up : this.down);
      }
      this.swapNeighbors();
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
