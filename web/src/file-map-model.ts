// ファイルの図（#72）に描く箱と線を、ファイルの前後から決める
import type { FileMapResponse, FileUser } from "./api-types";
import type { Edge } from "./layout";
import type { Kind } from "./map-model";

// MAP-06。1 つの列に出す箱の数。画面案の大きいリポジトリの図と同じく、多い分は最後の 1 つを「ほか N」にする
const slots = 5;

export type FileNode = { path: string; test: boolean; depth: number };
export type MoreNode = { id: string; hidden: string[]; tests: boolean };

export type FileGraph = {
  files: Map<string, FileNode>;
  more: Map<string, MoreNode>;
  edges: Array<Edge & { kind: Kind }>;
  columns: Map<string, number>;
};

const kindRank: Record<Kind, number> = { plain: 0, test: 1, impact: 2 };

function byPath(x: FileNode, y: FileNode) {
  if (x.path === y.path) {
    return 0;
  }
  return x.path < y.path ? -1 : 1;
}

// 列は、使っている側を段の数だけ左に、使われる側を 1 つ右に置く
function nodesOf(data: FileMapResponse) {
  const nodes: Placed[] = [{ path: data.selected, test: data.selectedTest, depth: 0, column: 0 }];
  for (const user of data.users ?? []) {
    nodes.push({ path: user.path, test: user.test, depth: user.depth, column: -user.depth });
  }
  for (const used of data.used ?? []) {
    nodes.push({ path: used.path, test: used.test, depth: -1, column: 1 });
  }
  return nodes;
}

// 使っている側の線は、影響が伝わる線。列は段なので、左から右へ進まない線は描かない（#6）
function userEdges(users: FileUser[], columns: Map<string, number>) {
  return users.flatMap((user) =>
    (user.links ?? [])
      .filter((to) => (columns.get(user.path) ?? 0) < (columns.get(to) ?? 0))
      .map((to): Edge & { kind: Kind } => ({ from: user.path, to, kind: user.test ? "test" : "impact" })),
  );
}

function edgesOf(data: FileMapResponse, columns: Map<string, number>) {
  const used = (data.used ?? []).map((file): Edge & { kind: Kind } => ({
    from: data.selected,
    to: file.path,
    kind: "plain",
  }));
  return [...userEdges(data.users ?? [], columns), ...used];
}

type Placed = FileNode & { column: number };

// MAP-06。列ごとに、名前の順に初めの箱だけを出し、多い分は「ほか N」にまとめる。shownAs は、ファイルを描く箱
function fold(nodes: Placed[]) {
  const byColumn = new Map<number, Placed[]>();
  for (const node of nodes) {
    const row = byColumn.get(node.column) ?? [];
    row.push(node);
    byColumn.set(node.column, row);
  }
  const files = new Map<string, FileNode>();
  const more = new Map<string, MoreNode>();
  const columns = new Map<string, number>();
  const shownAs = new Map<string, string>();
  for (const [column, row] of byColumn) {
    const sorted = row.toSorted(byPath);
    const kept = sorted.length > slots ? sorted.slice(0, slots - 1) : sorted;
    for (const node of kept) {
      files.set(node.path, node);
      columns.set(node.path, column);
    }
    const folded = sorted.slice(kept.length);
    const hidden = folded.map((node) => node.path);
    if (hidden.length > 0) {
      // U+FFFF は文字に使わない符号なので、ファイルの path と重ならない
      const id = `\uFFFFほか ${column}`;
      more.set(id, { id, hidden, tests: folded.some((node) => node.test) });
      columns.set(id, column);
      for (const path of hidden) {
        shownAs.set(path, id);
      }
    }
  }
  return { files, more, columns, shownAs };
}

// まとめた箱へ向かう線は 1 本にまとめ、影響、テスト、通常の順に強い種類を残す
function mergeEdges(edges: Array<Edge & { kind: Kind }>, shownAs: Map<string, string>) {
  const merged = new Map<string, Edge & { kind: Kind }>();
  for (const edge of edges) {
    const from = shownAs.get(edge.from) ?? edge.from;
    const to = shownAs.get(edge.to) ?? edge.to;
    const key = `${from}\n${to}`;
    const before = merged.get(key);
    if (from !== to && (before === undefined || kindRank[edge.kind] > kindRank[before.kind])) {
      merged.set(key, { from, to, kind: edge.kind });
    }
  }
  return [...merged.values()];
}

export function fileGraph(data: FileMapResponse): FileGraph {
  const nodes = nodesOf(data);
  const { files, more, columns, shownAs } = fold(nodes);
  const edges = mergeEdges(edgesOf(data, new Map(nodes.map((node) => [node.path, node.column]))), shownAs);
  return { files, more, edges, columns };
}
