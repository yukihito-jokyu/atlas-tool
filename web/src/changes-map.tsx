// DIF-09。確認する場所の図。画面案 Fin-DiffGraph
import { useMemo } from "react";

import type { ChangesResponse } from "./api-types";
import { changeGraph } from "./changes-map-model";
import type { ChangeNode } from "./changes-map-model";
import { FoldedMap } from "./folded-map";
import type { Box } from "./layout";
import { slots } from "./map-fold";
import { marks, placeOf } from "./map-model";
import type { Mark } from "./map-model";
import { FullName, Name } from "./map-parts";
import { useOpenColumns } from "./map-views";
import { graphHref } from "./screens";

const changedTitle = "変更した関数";
const sides = { users: "影響する関数", used: changedTitle };
// 箱の上の文字と、その上の見出しの高さ。changes-map.css の行の高さと同じ
const lineHeight = 20;
const lineGap = 6;

function markOf({ column }: ChangeNode): Mark {
  if (column === 0) {
    return "selected";
  }
  return column === -1 ? "direct" : "indirect";
}

// 画面案のとおり、確認した箱には、テストの有無の代わりに「確認した」と書く
function testedText({ target }: ChangeNode, marked?: ReadonlySet<string>) {
  if (target && marked?.has(target.fullName)) {
    return "確認した";
  }
  return target && (target.tested ? "テストあり" : "テストなし");
}

type BoxProps = { node: ChangeNode; marked: ReadonlySet<string> | undefined };

function Texts({ node, marked }: BoxProps) {
  const tested = testedText(node, marked);
  return (
    <>
      {node.mark !== "" && <span className="map-mark changes-mark">{node.mark}</span>}
      <Name dir={node.name} separator="." />
      {tested !== undefined && <span className="map-size">{tested}</span>}
      {node.place !== "" && (
        <span className="map-size">
          <Name dir={node.place} />
        </span>
      )}
      <FullName text={node.details} />
    </>
  );
}

function ChangeBox({ node, box, marked }: BoxProps & { box: Box }) {
  const { target, column, fullMark, name } = node;
  const common = { className: "map-box changes-box", "data-path": node.id, "data-mark": markOf(node) };

  // 画面案のとおり、変更した関数は押せない。「つながり」には、足した関数も、削除した関数もないことがある
  if (target === undefined) {
    return (
      <div {...common} style={placeOf(box)}>
        <span className="visually-hidden">
          {changedTitle} {node.details}
        </span>
        <span aria-hidden="true" className="changes-texts">
          <Texts node={node} marked={marked} />
        </span>
      </div>
    );
  }
  const { file, fullName, line } = target;
  // 支援技術には、箱に書かないテストの有無も伝える
  const label = [
    `${-column} 段`,
    fullMark,
    name,
    marked?.has(fullName) && "確認した",
    testedText(node),
    `${file}:${line}`,
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <a
      {...common}
      href={graphHref({ unit: "function", file, function: fullName, line: String(line) })}
      aria-label={label}
      style={placeOf(box)}
      // つかんで動かすのを、リンクを運ぶことにしない
      draggable={false}
    >
      <Texts node={node} marked={marked} />
    </a>
  );
}

// 段は、箱の名前で支援技術に伝わる
function Heading({ node, box, hasEntry }: { node: ChangeNode; box: Box; hasEntry: boolean }) {
  const { left, top } = placeOf(box);
  const above = lineGap + lineHeight * (node.mark === "" ? 1 : 1 + 1);
  return (
    <span
      className="changes-heading"
      aria-hidden="true"
      data-mark={markOf(node)}
      style={{ left, top: Number(top) - above }}
    >
      {node.column === 0 ? changedTitle : `${-node.column} 段${hasEntry ? " · 入口" : ""}`}
    </span>
  );
}

function ChangesLegend({ hasBefore }: { hasBefore: boolean }) {
  const boxes = [
    { mark: "selected", text: changedTitle },
    { mark: "direct", text: marks.direct.legend },
    { mark: "indirect", text: marks.indirect.legend },
  ];
  return (
    <ul className="map-legend" aria-label="凡例">
      {boxes.map(({ mark, text }) => (
        <li key={mark}>
          <span className="legend-box" data-mark={mark} />
          {text}
        </li>
      ))}
      <li>
        <span className="legend-line" data-kind="impact" />
        呼ぶ側から呼ばれる側へ
      </li>
      {hasBefore && (
        <li>
          <span className="legend-line" data-kind="before" />
          変える前のコードの呼び出し
        </li>
      )}
    </ul>
  );
}

function columnsWith(nodes: ChangeNode[], isCounted: (node: ChangeNode) => boolean) {
  const counts = new Map<number, number>();
  for (const { column } of nodes.filter((node) => isCounted(node))) {
    counts.set(column, (counts.get(column) ?? 0) + 1);
  }
  return counts;
}

export function ChangesMap({ data, marked }: { data: ChangesResponse; marked: ReadonlySet<string> | undefined }) {
  const graph = useMemo(() => {
    const { nodes, edges } = changeGraph(data);
    const folded = [...columnsWith(nodes, () => true)].filter(([, count]) => count > slots).map(([column]) => column);
    return {
      nodes,
      edges,
      entries: columnsWith(nodes, ({ target }) => (target?.entries ?? []).length > 0),
      foldsChanged: folded.includes(0),
      foldsPlaces: folded.some((column) => column !== 0),
      hasBefore: nodes.some(({ target }) => target?.before),
      // 初めに出す、変更した関数
      selected:
        nodes
          .filter(({ column }) => column === 0)
          .map(({ id }) => id)
          .toSorted()[0] ?? "",
    };
  }, [data]);
  const [open] = useOpenColumns();

  return (
    <>
      <FoldedMap
        graph={graph}
        selected={graph.selected}
        colored
        legend={<ChangesLegend hasBefore={graph.hasBefore} />}
        headroom={lineHeight}
        sides={sides}
        open={open}
        renderBox={(node, box, isTop) => [
          isTop && (
            <Heading key={`${node.id} heading`} node={node} box={box} hasEntry={graph.entries.has(node.column)} />
          ),
          <ChangeBox key={node.id} node={node} box={box} marked={marked} />,
        ]}
      />
      <p className="place-none">
        線は、段を決めた呼び出しです。同じ列どうしと、左へ戻る呼び出しは描いていません。
        {graph.foldsPlaces &&
          "影響する関数が多い段では、入口を受け付けるものを先に出し、残りを「ほか」にまとめます。すべての名前は「一覧」で見られます。"}
        {graph.foldsChanged && "変更した関数が多いときは、影響が広がるものを先に出し、残りを「ほか」にまとめます。"}
      </p>
    </>
  );
}
