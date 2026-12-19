// 層に分ける配置（#67）の前半。箱を層に割り当て、長い線に中継点を置き、線の交差が少ない並びを探す
export type Edge = { from: string; to: string };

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

// 中継点は 10 万を超えることがあり、Math.max に広げて渡すと引数が多すぎて失敗する
export function largest(values: number[]) {
  let most = 0;
  for (const value of values) {
    most = Math.max(most, value);
  }
  return most;
}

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

// 列を決めた図（MAP-06）。同じ列どうしの線と、戻る線は、描き方が決まるまで除く（#6）
function fixedLayers(names: string[], pairs: Array<[number, number]>, columns: Map<string, number>) {
  const fixed = names.map((name) => columns.get(name) ?? 0);
  const first = -largest(fixed.map((column) => -column));
  const layer = fixed.map((column) => column - first);
  return { layer, pairs: pairs.filter(([from, to]) => valueAt(layer, from) < valueAt(layer, to)) };
}

export type Fixed = { columns: Map<string, number>; last: Set<string> };

// 番号 0 から names.length - 1 が箱で、その先が中継点
export class Layers {
  readonly names: string[];
  readonly chains: Chain[] = [];
  readonly layerOf: number[];
  readonly up: number[][];
  readonly down: number[][];
  readonly rows: number[][] = [];
  readonly position: number[] = [];
  private readonly last: Set<number>;

  // fixed があれば、箱を columns の列に置き、last の箱を列の末尾に置く。なければ、線の向きで列を決める
  constructor(names: string[], edges: Edge[], fixed?: Fixed) {
    this.names = names.toSorted(byName);
    this.last = new Set([...(fixed?.last ?? [])].map((name) => this.names.indexOf(name)));
    let pairs = pairsOf(this.names, edges);
    if (fixed === undefined) {
      this.layerOf = assignLayers(this.names.length, pairs);
    } else {
      const layers = fixedLayers(this.names, pairs, fixed.columns);
      this.layerOf = layers.layer;
      pairs = layers.pairs;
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
    const row = listAt(this.rows, layer);
    for (let i = 0; i + 1 < row.length; i++) {
      const a = valueAt(row, i);
      const b = valueAt(row, i + 1);
      if (this.pairCrossings(a, b) > this.pairCrossings(b, a)) {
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
      this.setRow(layer, [...row.filter((node) => !this.last.has(node)), ...row.filter((node) => this.last.has(node))]);
    }
  }
}
