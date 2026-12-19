// 大きいリポジトリの、選んだパッケージの前後だけを描く図（MAP-06）
import { useMemo } from "react";

import type { PackagesResponse } from "./api-types";
import { FoldedMap } from "./folded-map";
import type { MapEdge, MapNode } from "./map-fold";
import { markOf } from "./map-model";
import { PackageBox, TestBox } from "./package-box";
import { isTestOnly, testBoxOf } from "./package-model";
import type { Package } from "./package-model";

// 影響の段。使われる側とテストは、段を持たないので undefined にする
type PackageNode = MapNode & { pkg: Package; depth: number | undefined };

// 選んだパッケージを確かめるテスト。import するだけのパッケージのテストも、直したときに壊れうるので入れる
function testersOf(packages: Package[], selected: Package) {
  return packages.filter((pkg) =>
    pkg === selected ? pkg.testFiles > 0 && !isTestOnly(pkg) : (pkg.testImports ?? []).includes(selected.path),
  );
}

// 使っている側は、段の数だけ左に置く。import は 1 段手前へ進むものだけを描く。同じ段どうしの import は描かない（要件定義書の 5.4）
function usersOf(data: PackagesResponse, byPath: Map<string, Package>) {
  const depths = new Map([[data.selected, 0], ...(data.impacts ?? []).map((i): [string, number] => [i.path, i.depth])]);
  const nodes = [...depths].flatMap(([path, depth]): PackageNode[] => {
    const pkg = byPath.get(path);
    return pkg === undefined ? [] : [{ id: path, test: isTestOnly(pkg), column: -depth, pkg, depth }];
  });
  const edges = (data.imports ?? [])
    .filter(({ from, to }) => (depths.get(from) ?? 0) > 0 && depths.get(from) === (depths.get(to) ?? -1) + 1)
    .map(({ from, to }): MapEdge => ({ from, to, kind: "impact" }));
  return { nodes, edges };
}

// テストのファイルだけのパッケージを選んだときは、そのテストが使うものを、使われる側に出す
function usedBy(data: PackagesResponse, selected: Package) {
  if (isTestOnly(selected)) {
    return (selected.testImports ?? []).map((to): MapEdge => ({ from: selected.path, to, kind: "test" }));
  }
  return (data.imports ?? [])
    .filter(({ from }) => from === selected.path)
    .map(({ to }): MapEdge => ({ from: selected.path, to, kind: "plain" }));
}

function graphOf(data: PackagesResponse, hideTests: boolean) {
  const packages = data.packages ?? [];
  const byPath = new Map(packages.map((pkg) => [pkg.path, pkg]));
  const selected = byPath.get(data.selected);
  const { nodes, edges } = usersOf(data, byPath);
  if (selected === undefined) {
    return { nodes, edges };
  }
  for (const edge of usedBy(data, selected)) {
    const pkg = byPath.get(edge.to);
    if (pkg !== undefined) {
      nodes.push({ id: edge.to, test: isTestOnly(pkg), column: 1, pkg, depth: undefined });
      edges.push(edge);
    }
  }
  for (const pkg of hideTests ? [] : testersOf(packages, selected)) {
    const id = testBoxOf(pkg);
    nodes.push({ id, test: true, column: -1, pkg, depth: undefined });
    edges.push({ from: id, to: selected.path, kind: "test" });
  }
  return { nodes, edges };
}

export function PackageNear({
  data,
  hideTests,
  colored,
  open,
  onSelect,
}: {
  data: PackagesResponse;
  hideTests: boolean;
  colored: boolean;
  open: string;
  onSelect: (path: string) => void;
}) {
  const graph = useMemo(() => graphOf(data, hideTests), [data, hideTests]);

  return (
    <FoldedMap
      graph={graph}
      selected={data.selected}
      colored={colored}
      line="import している"
      open={open}
      renderBox={(node, box) =>
        node.id === node.pkg.path ? (
          <PackageBox key={node.id} pkg={node.pkg} mark={markOf(node.depth, colored)} box={box} onSelect={onSelect} />
        ) : (
          <TestBox key={node.id} pkg={node.pkg} id={node.id} box={box} />
        )
      }
    />
  );
}
