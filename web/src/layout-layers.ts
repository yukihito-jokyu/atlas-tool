// 層に分ける配置（#67）の前半。箱を層に割り当てる
export type Edge = { from: string; to: string };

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

export function byName(x: string, y: string) {
  if (x === y) {
    return 0;
  }
  return x < y ? -1 : 1;
}

// 同じ結果からいつも同じ配置にするため、名前の順に並べ直す（MAP-13）。同じ組は除く
export function pairsOf(names: string[], edges: Edge[]) {
  const index = new Map(names.map((name, i) => [name, i]));
  const keys = new Set<string>();
  const pairs: Array<[number, number]> = [];
  for (const edge of edges.toSorted((x, y) => byName(x.from, y.from) || byName(x.to, y.to))) {
    const from = index.get(edge.from) ?? -1;
    const to = index.get(edge.to) ?? -1;
    const key = `${from} ${to}`;
    if (from >= 0 && to >= 0 && !keys.has(key)) {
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
export function assignLayers(count: number, pairs: Array<[number, number]>) {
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

// 列を決めた図（MAP-06）。turns は、前の列へ進まない線
export function fixedLayers(names: string[], pairs: Array<[number, number]>, columns: Map<string, number>) {
  const fixed = names.map((name) => columns.get(name) ?? 0);
  const first = -largest(fixed.map((column) => -column));
  const layer = fixed.map((column) => column - first);
  const isForward = ([from, to]: [number, number]) => valueAt(layer, from) < valueAt(layer, to);
  return { layer, pairs: pairs.filter((pair) => isForward(pair)), turns: pairs.filter((pair) => !isForward(pair)) };
}
