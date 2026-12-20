// MAP-06。1 つの列に多い分を「ほか N」にまとめ、押した数だけ開く。ファイルとディレクトリの単位が共有する
import type { Edge } from "./layout";
import type { Kind } from "./map-model";
import { replaceScreenParams } from "./screens";

// 1 つの列に出す箱の数。画面案の大きいリポジトリの図と同じく、多い分は最後の 1 つを「ほか N」にする
export const slots = 5;
// 1 回に開く数。数百の箱を 1 度に出すと、列が画面の何十倍にもなる
const step = 20;

// column は、選んだものを 0 とし、使っている側は段の数だけ左、使われる側は 1 つ右
export type MapNode = { id: string; test: boolean; column: number };
export type MapEdge = Edge & { kind: Kind };

// hidden は、まとめた数。next は、次に押すと開くもの
export type More = { hidden: number; tests: number; next: string[]; extra: number };

export type FoldedGraph<T extends MapNode> = {
  nodes: Map<string, T>;
  folds: Map<string, { id: string; column: number; more: More | undefined }>;
  edges: MapEdge[];
  columns: Map<string, number>;
  // 多い列の箱を、上から順に並べたもの
  rows: string[][];
};

const kindRank: Record<Kind, number> = { plain: 0, before: 1, test: 2, impact: 3 };

// URL の open は「left1-20.right1-40」の形で（一覧は list-100）、列ごとに、初めの数より多く出している数を持つ
export function columnKey(column: number) {
  return `${column < 0 ? "left" : "right"}${Math.abs(column)}`;
}

function parseOpen(open: string) {
  const parts = open.split(".").flatMap((part): Array<[string, number]> => {
    const [, key = "", extra = ""] = /^([a-z]+\d*)-(\d{1,6})$/u.exec(part) ?? [];
    return key === "" ? [] : [[key, Number(extra)]];
  });
  return new Map(parts);
}

export function setOpened(open: string, key: string, extra: number) {
  const next = parseOpen(open);
  if (extra > 0) {
    next.set(key, extra);
  } else {
    next.delete(key);
  }
  // 続けて押すたびに履歴に積むと、「戻る」で前に選んでいたものに戻れない
  replaceScreenParams({ open: [...next].map(([name, count]) => `${name}-${count}`).join(".") });
}

// row のうち、出す数と、まとめる分。1 つだけ残る分は、まとめても場所が減らないので出す
export function foldRow(
  row: Array<Pick<MapNode, "id" | "test">>,
  first: number,
  open: string,
  { key, by = step }: { key: string; by?: number },
) {
  const extra = parseOpen(open).get(key) ?? 0;
  const rest = row.length - first - extra;
  if (rest <= 1) {
    return { shown: row.length, more: undefined, opened: extra > 0 && row.length > first + 1 };
  }
  const hidden = row.slice(first + extra);
  const next = hidden.slice(0, hidden.length <= by + 1 ? hidden.length : by).map((node) => node.id);
  const tests = hidden.filter((node) => node.test).length;
  return { shown: first + extra, more: { hidden: rest, tests, next, extra: extra + next.length }, opened: extra > 0 };
}

// テストは影響の後に読むので、テスト以外を先に、その中では名前の順に出す
function inOrder(x: MapNode, y: MapNode) {
  if (x.test !== y.test) {
    return x.test ? 1 : -1;
  }
  if (x.id === y.id) {
    return 0;
  }
  return x.id < y.id ? -1 : 1;
}

function rowsOf<T extends MapNode>(nodes: T[]) {
  const byColumn = new Map<number, T[]>();
  for (const node of nodes) {
    const row = byColumn.get(node.column) ?? [];
    row.push(node);
    byColumn.set(node.column, row);
  }
  return byColumn;
}

// まとめた箱へ向かう線は 1 本にまとめ、影響、テスト、変える前、通常の順に強い種類を残す
function mergeEdges(edges: MapEdge[], shownAs: Map<string, string>) {
  const merged = new Map<string, MapEdge>();
  for (const edge of edges) {
    const from = shownAs.get(edge.from) ?? edge.from;
    const to = shownAs.get(edge.to) ?? edge.to;
    const key = `${from}\n${to}`;
    const before = merged.get(key);
    // 同じ「ほか N」にまとめた箱どうしの線を、自分への線にしない
    if ((from !== to || from === edge.from) && (before === undefined || kindRank[edge.kind] > kindRank[before.kind])) {
      merged.set(key, { from, to, kind: edge.kind });
    }
  }
  return [...merged.values()];
}

export function foldGraph<T extends MapNode>(nodes: T[], edges: MapEdge[], open: string): FoldedGraph<T> {
  const graph: FoldedGraph<T> = { nodes: new Map(), folds: new Map(), edges: [], columns: new Map(), rows: [] };
  const shownAs = new Map<string, string>();
  for (const [column, unsorted] of rowsOf(nodes)) {
    const row = unsorted.toSorted(inOrder);
    const { shown, more, opened } = foldRow(row, slots - 1, open, { key: columnKey(column) });
    const ids = row.slice(0, shown).map((node) => node.id);
    for (const node of row.slice(0, shown)) {
      graph.nodes.set(node.id, node);
    }
    // U+FFFF は文字に使わない符号なので、ファイルとパッケージの path と重ならない
    const moreId = `\uFFFFほか ${column}`;
    if (more !== undefined) {
      graph.folds.set(moreId, { id: moreId, column, more });
      ids.push(moreId);
    }
    if (opened) {
      const id = `\uFFFFたたむ ${column}`;
      graph.folds.set(id, { id, column, more: undefined });
      ids.push(id);
    }
    for (const node of row.slice(shown)) {
      shownAs.set(node.id, moreId);
    }
    for (const id of ids) {
      graph.columns.set(id, column);
    }
    if (row.length > slots) {
      graph.rows.push(ids);
    }
  }
  return { ...graph, edges: mergeEdges(edges, shownAs) };
}
