import { useLayoutEffect, useMemo, useRef } from "react";

import type { FileMapResponse } from "./api-types";
import { fileGraph } from "./file-map-model";
import type { FileNode, MoreNode } from "./file-map-model";
import { WarningIcon } from "./icons";
import { layoutLayers } from "./layout";
import type { Box } from "./layout";
import { markOf, marks, padding, placeOf, spacing } from "./map-model";
import { FullName, Legend, Lines, Name } from "./map-parts";
import { useCodeWidth, usePaneClosed } from "./panes";
import { setScreenParams } from "./screens";

function splitPath(path: string) {
  const cut = path.lastIndexOf("/");
  return { name: path.slice(cut + 1), dir: path.slice(0, Math.max(cut, 0)) };
}

type BoxProps = { box: Box; colored: boolean };

// MAP-07。テストは段に依らず、テストの色と「テスト」の文字で示す。選んだテストは、「選択中」に「テスト」の文字を足す。
// 使われる側は、段を持たない
function markOfNode(node: FileNode, colored: boolean) {
  const depth = node.depth < 0 || (node.test && node.depth > 0) ? undefined : node.depth;
  const mark = markOf(depth, colored);
  if (mark !== undefined) {
    return { mark, shown: node.test ? `${marks[mark].label} テスト` : marks[mark].label };
  }
  return { mark, shown: node.test ? "テスト" : undefined };
}

function FileBox({ node, box, colored }: BoxProps & { node: FileNode }) {
  const { name, dir } = splitPath(node.path);
  const { mark, shown } = markOfNode(node, colored);

  return (
    <button
      type="button"
      className="map-box map-file-box"
      data-path={node.path}
      data-mark={mark}
      data-test={node.test ? "" : undefined}
      aria-pressed={mark === "selected"}
      aria-label={[shown, name, dir].filter(Boolean).join(" ")}
      style={placeOf(box)}
      // 前のファイルで選んでいた関数と行は、別のファイルに使わない
      onClick={() => setScreenParams({ file: node.path, function: "", line: "" })}
    >
      {shown !== undefined && (
        <span className="map-mark">
          {mark === "direct" && <WarningIcon />}
          {shown}
        </span>
      )}
      <b className="map-file">{name}</b>
      {dir !== "" && (
        <span className="map-size">
          <Name dir={dir} />
        </span>
      )}
      <FullName text={node.path} />
    </button>
  );
}

// MAP-06。まとめた分を押して開くこと（#77）は、まだできない
function MoreBox({ more, box }: { more: MoreNode; box: Box }) {
  const first = splitPath(more.hidden[0] ?? "").name;
  return (
    <div className="map-more" style={placeOf(box)}>
      <b>ほか {more.hidden.length}ファイル</b>
      <span className="map-size">{first} など</span>
    </div>
  );
}

export function FileGraph({ data, colored }: { data: FileMapResponse; colored: boolean }) {
  const graph = useMemo(() => fileGraph(data), [data]);
  const layout = useMemo(
    () =>
      layoutLayers([...graph.columns.keys()], graph.edges, spacing, {
        columns: graph.columns,
        last: new Set(graph.more.keys()),
      }),
    [graph],
  );
  const kinds = new Map(graph.edges.map((edge) => [`${edge.from}\n${edge.to}`, edge.kind]));
  const kindOf = (from: string, to: string) => {
    const kind = kinds.get(`${from}\n${to}`) ?? "plain";
    return kind === "impact" && !colored ? "plain" : kind;
  };
  // まとめた箱からもテストの点線を引くので、中身にテストがあれば凡例に出す
  const tests =
    [...graph.files.values()].some((node) => node.test) || [...graph.more.values()].some((more) => more.tests);
  const scroll = useRef<HTMLDivElement>(null);

  // 使っている側の段が多いと、選んだ箱が欄の外に出る。描き直すたびに合わせると、利用者が送った位置を戻してしまうので、
  // 選び直したときと、欄を閉じるか開くか、境目を動かし終えて、図の幅が変わったときだけ合わせる
  const { selected } = data;
  const treeClosed = usePaneClosed("tree");
  const codeClosed = usePaneClosed("code");
  const codeWidth = useCodeWidth();
  useLayoutEffect(() => {
    const area = scroll.current;
    const box = area?.querySelector(`[data-path="${CSS.escape(selected)}"]`);
    if (area === null || box === null || box === undefined) {
      return;
    }
    const rect = box.getBoundingClientRect();
    const view = area.getBoundingClientRect();
    const right = view.left + area.clientWidth;
    if (rect.right > right) {
      area.scrollLeft += rect.right - right;
    } else if (rect.left < view.left) {
      area.scrollLeft -= view.left - rect.left;
    }
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [selected, treeClosed, codeClosed, codeWidth]);

  return (
    <div className="map-card">
      <div className="map-scroll" ref={scroll}>
        <div
          className="map-canvas"
          style={{
            width: layout.width + padding.left + padding.right,
            height: layout.height + padding.top + padding.bottom,
          }}
        >
          <Lines layout={layout} kindOf={kindOf} />
          {layout.boxes.map((box) => {
            const node = graph.files.get(box.id);
            const more = graph.more.get(box.id);
            if (node !== undefined) {
              return <FileBox key={box.id} node={node} box={box} colored={colored} />;
            }
            return more === undefined ? null : <MoreBox key={box.id} more={more} box={box} />;
          })}
        </div>
      </div>
      <Legend line="使っている" colored={colored} tests={tests} />
    </div>
  );
}
