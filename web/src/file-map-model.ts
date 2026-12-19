// ファイルの図（#72）に描く箱と線を、ファイルの前後から決める
import type { FileMapResponse, FileUser } from "./api-types";
import type { MapEdge, MapNode } from "./map-fold";

// id は、ファイルの path。使われる側は、影響の段を持たないので、depth を -1 にする
export type FileNode = MapNode & { depth: number };

// 列は、使っている側を段の数だけ左に、使われる側を 1 つ右に置く
function nodesOf(data: FileMapResponse) {
  const nodes: FileNode[] = [{ id: data.selected, test: data.selectedTest, depth: 0, column: 0 }];
  for (const user of data.users ?? []) {
    nodes.push({ id: user.path, test: user.test, depth: user.depth, column: -user.depth });
  }
  for (const used of data.used ?? []) {
    nodes.push({ id: used.path, test: used.test, depth: -1, column: 1 });
  }
  return nodes;
}

// 使っている側の線は、影響が伝わる線。列は段なので、左から右へ進まない線は描かない（#6）
function userEdges(users: FileUser[], columns: Map<string, number>) {
  return users.flatMap((user) =>
    (user.links ?? [])
      .filter((to) => (columns.get(user.path) ?? 0) < (columns.get(to) ?? 0))
      .map((to): MapEdge => ({ from: user.path, to, kind: user.test ? "test" : "impact" })),
  );
}

export function fileGraph(data: FileMapResponse) {
  const nodes = nodesOf(data);
  const used = (data.used ?? []).map((file): MapEdge => ({ from: data.selected, to: file.path, kind: "plain" }));
  const edges = [...userEdges(data.users ?? [], new Map(nodes.map((node) => [node.id, node.column]))), ...used];
  return { nodes, edges };
}
