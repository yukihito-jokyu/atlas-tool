// MAP-06。選んだものの前後だけを描く図。ファイルの単位と、大きいリポジトリのディレクトリの単位が共有する
import { useLayoutEffect, useMemo } from "react";
import type { ReactNode } from "react";

import { FoldBox } from "./fold-box";
import { useFolding } from "./folding";
import { layoutLayers } from "./layout";
import type { Box, Layout } from "./layout";
import { MapCard } from "./map-card";
import { columnKey, foldGraph, slots } from "./map-fold";
import type { MapEdge, MapNode } from "./map-fold";
import { padding, placeOf, spacing } from "./map-model";
import { Legend, Lines } from "./map-parts";

type Sides = { users: string; used: string };

const usingSides: Sides = { users: "使っている側", used: "使われる側" };

function sideOf(column: number, sides: Sides) {
  return column < 0 ? `${sides.users} ${-column} 段目` : sides.used;
}

// 使われる側は選んだ箱の 1 つ右の列にあるので、選んだ箱が隠れない範囲で、その列まで見せる
function showSelected(area: HTMLElement, box: HTMLElement) {
  const rect = box.getBoundingClientRect();
  const view = area.getBoundingClientRect();
  const right = view.left + area.clientWidth;
  const next = rect.right + rect.width * (1 + (spacing.gapX + padding.right) / spacing.width);
  if (next > right) {
    area.scrollBy(Math.min(next - right, rect.left - view.left), 0);
  } else if (rect.left < view.left) {
    area.scrollBy(rect.left - view.left, 0);
  }
}

// 上に、列の見出しの分を空ける
function lowered(layout: Layout, by: number): Layout {
  return {
    width: layout.width,
    height: layout.height + by,
    boxes: layout.boxes.map((box) => ({ ...box, y: box.y + by })),
    lines: layout.lines.map((line) => ({ ...line, points: line.points.map(([x, y]) => [x, y + by]) })),
  };
}

export function FoldedMap<T extends MapNode>({
  graph,
  selected,
  colored,
  line = "",
  legend,
  headroom = 0,
  sides = usingSides,
  open,
  width = "",
  renderBox,
}: {
  graph: { nodes: T[]; edges: MapEdge[] };
  selected: string;
  colored: boolean;
  line?: string;
  // ないときは、line の線と、選んだものとの関わりを書く
  legend?: ReactNode;
  headroom?: number;
  sides?: Sides;
  open: string;
  // 図の幅を変えるものが変わると、変わる値
  width?: string;
  // isTop は、列のいちばん上の箱であること
  renderBox: (node: T, box: Box, isTop: boolean) => ReactNode;
}) {
  const folded = useMemo(() => foldGraph(graph.nodes, graph.edges, open), [graph, open]);
  const layout = useMemo(() => {
    const { columns, rows, edges } = folded;
    const placed = lowered(layoutLayers([...columns.keys()], edges, spacing, { columns, rows, head: slots }), headroom);
    // Tab で、左の列から、上から順に移れるようにする
    return { ...placed, boxes: placed.boxes.toSorted((a, b) => a.x - b.x || a.y - b.y) };
  }, [folded, headroom]);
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
    <MapCard
      layout={layout}
      area={area}
      picture={selected}
      status={status}
      // まとめた箱からもテストの点線を引くので、中身にテストがあれば凡例に出す
      legend={legend ?? <Legend line={line} colored={colored} tests={graph.nodes.some((node) => node.test)} />}
    >
      <Lines layout={layout} kindOf={kindOf} />
      {layout.boxes.map((box, i) => {
        const fold = folded.folds.get(box.id);
        const node = folded.nodes.get(box.id);
        if (fold !== undefined) {
          return (
            <FoldBox
              key={box.id}
              side={sideOf(fold.column, sides)}
              foldKey={columnKey(fold.column)}
              more={fold.more}
              first={slots - 1}
              style={placeOf(box)}
              onPress={press}
            />
          );
        }
        return node && renderBox(node, box, layout.boxes[i - 1]?.x !== box.x);
      })}
    </MapCard>
  );
}
