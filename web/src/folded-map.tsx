// MAP-06。選んだものの前後だけを描く図。ファイルの単位と、大きいリポジトリのディレクトリの単位が共有する
import { useLayoutEffect, useMemo } from "react";
import type { ReactNode } from "react";

import { FoldBox } from "./fold-box";
import { useFolding } from "./folding";
import { layoutLayers } from "./layout";
import type { Box } from "./layout";
import { columnKey, foldGraph, slots } from "./map-fold";
import type { MapEdge, MapNode } from "./map-fold";
import { padding, placeOf, spacing } from "./map-model";
import { Legend, Lines } from "./map-parts";

function sideOf(column: number) {
  return column < 0 ? `使っている側 ${-column} 段目` : "使われる側";
}

function showSelected(area: HTMLElement, box: HTMLElement) {
  const rect = box.getBoundingClientRect();
  const view = area.getBoundingClientRect();
  const right = view.left + area.clientWidth;
  if (rect.right > right) {
    area.scrollBy(rect.right - right, 0);
  } else if (rect.left < view.left) {
    area.scrollBy(rect.left - view.left, 0);
  }
}

export function FoldedMap<T extends MapNode>({
  graph,
  selected,
  colored,
  line,
  open,
  width = "",
  renderBox,
}: {
  graph: { nodes: T[]; edges: MapEdge[] };
  selected: string;
  colored: boolean;
  line: string;
  open: string;
  // 図の幅を変えるものが変わると、変わる値
  width?: string;
  renderBox: (node: T, box: Box) => ReactNode;
}) {
  const folded = useMemo(() => foldGraph(graph.nodes, graph.edges, open), [graph, open]);
  const layout = useMemo(() => {
    const { columns, rows, edges } = folded;
    const placed = layoutLayers([...columns.keys()], edges, spacing, { columns, rows, head: slots });
    // Tab で、左の列から、上から順に移れるようにする
    return { ...placed, boxes: placed.boxes.toSorted((a, b) => a.x - b.x || a.y - b.y) };
  }, [folded]);
  const { area, status, press } = useFolding(open, layout);
  const kinds = new Map(folded.edges.map((edge) => [`${edge.from}\n${edge.to}`, edge.kind]));
  const kindOf = (from: string, to: string) => {
    const kind = kinds.get(`${from}\n${to}`) ?? "plain";
    return kind === "impact" && !colored ? "plain" : kind;
  };

  // 使っている側の段が多いと、選んだ箱が欄の外に出る。描き直すたびに合わせると、利用者が送った位置を戻してしまうので、
  // 選び直したときと、図の幅が変わったときだけ合わせる
  useLayoutEffect(() => {
    const box = area.current?.querySelector<HTMLElement>(`[data-path="${CSS.escape(selected)}"]`);
    if (area.current && box) {
      showSelected(area.current, box);
    }
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [area, selected, width]);

  return (
    <div className="map-card">
      <output className="map-status">{status}</output>
      <div className="map-scroll" ref={area}>
        <div
          className="map-canvas"
          style={{
            width: layout.width + padding.left + padding.right,
            height: layout.height + padding.top + padding.bottom,
          }}
        >
          <Lines layout={layout} kindOf={kindOf} />
          {layout.boxes.map((box) => {
            const fold = folded.folds.get(box.id);
            const node = folded.nodes.get(box.id);
            if (fold !== undefined) {
              return (
                <FoldBox
                  key={box.id}
                  side={sideOf(fold.column)}
                  foldKey={columnKey(fold.column)}
                  more={fold.more}
                  first={slots - 1}
                  style={placeOf(box)}
                  onPress={press}
                />
              );
            }
            return node && renderBox(node, box);
          })}
        </div>
      </div>
      {/* まとめた箱からもテストの点線を引くので、中身にテストがあれば凡例に出す */}
      <Legend line={line} colored={colored} tests={graph.nodes.some((node) => node.test)} />
    </div>
  );
}
