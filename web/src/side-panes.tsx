import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";

import { FileCode } from "./file-code";
import { FileTree } from "./file-tree";
import { CloseLeftIcon, OpenRightIcon } from "./icons";
import { minCodeWidth, setCodeWidth, setPaneClosed, useCodeWidth, usePaneClosed } from "./panes";
import type { Pane } from "./panes";
import { Splitter } from "./splitter";
import { Reloadable } from "./state-view";

const labels: Record<Pane, { close: string; open: string }> = {
  tree: { close: "ファイルの一覧をたたむ", open: "ファイルの一覧を開く" },
  code: { close: "コードを閉じる", open: "コードを開く" },
};

// 箱を横に 2 つ並べて見られる幅
const minGraphWidth = 360;
// file-map.css の、一覧の幅と右の余白、境目の幅
const treeSpace = 232;
const splitterSpace = 16;

function buttonId(pane: Pane) {
  return `pane-button-${pane}`;
}

function changeClosed(pane: Pane, closed: boolean) {
  flushSync(() => setPaneClosed(pane, closed));
  // 押したボタンは消えるので、代わりに出たボタンへフォーカスを移す
  document.querySelector<HTMLElement>(`#${buttonId(pane)}`)?.focus();
}

// MAP-03、MAP-04。画面案のとおり、開いている間は欄の右上に閉じるボタンを、閉じている間は見出しの左に開くボタンを出す
function PaneButton({ pane }: { pane: Pane }) {
  const closed = usePaneClosed(pane);

  return (
    <button
      id={buttonId(pane)}
      type="button"
      className={closed ? "pane-open" : "pane-close"}
      aria-expanded={!closed}
      aria-label={closed ? undefined : labels[pane].close}
      onClick={() => changeClosed(pane, !closed)}
    >
      {closed ? <OpenRightIcon /> : <CloseLeftIcon />}
      {closed && labels[pane].open}
    </button>
  );
}

// 閉じた欄は、開いたフォルダや読んでいた位置を残すため、外さずに隠す。ディレクトリの単位の一覧は、たためない
export function TreePane({ foldable }: { foldable: boolean }) {
  const closed = usePaneClosed("tree") && foldable;
  return (
    <section className="file-tree" aria-label="ファイルの一覧" hidden={closed}>
      {foldable && !closed && <PaneButton pane="tree" />}
      <Reloadable view={FileTree} />
    </section>
  );
}

// 図を使える幅で残したときの、コードの幅の上限
function useMaxCodeWidth(pane: { current: HTMLElement | null }) {
  const treeClosed = usePaneClosed("tree");
  const [room, setRoom] = useState(0);

  useLayoutEffect(() => {
    const all = pane.current?.parentElement;
    if (all === null || all === undefined) {
      return;
    }
    const measure = () => setRoom(Math.floor(all.getBoundingClientRect().width));
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(all);
    return () => observer.disconnect();
  }, [pane]);

  return Math.max(minCodeWidth, room - (treeClosed ? 0 : treeSpace) - splitterSpace - minGraphWidth);
}

export function CodePane({ file }: { file: string }) {
  const closed = usePaneClosed("code");
  const pane = useRef<HTMLDivElement>(null);
  const max = useMaxCodeWidth(pane);
  const saved = useCodeWidth();
  const [dragged, setDragged] = useState<number | null>(null);
  const width = Math.min(dragged ?? saved, max);
  // ファイルを選び直したら、読み終えるまで前のコードを出さない。境目を動かすたびに、コードを描き直さない
  const code = useMemo(() => <Reloadable key={file} view={FileCode} />, [file]);

  return (
    <div ref={pane} id="code-pane" className="connections-code" style={{ width }} hidden={closed}>
      {!closed && <PaneButton pane="code" />}
      {code}
      <Splitter
        label="コードの幅を変える"
        controls="code-pane"
        min={minCodeWidth}
        max={max}
        value={width}
        onDrag={setDragged}
        onChange={setCodeWidth}
        onEnter={() => changeClosed("code", true)}
      />
    </div>
  );
}

export function OpenButtons({ hasCode }: { hasCode: boolean }) {
  const treeClosed = usePaneClosed("tree");
  const codeClosed = usePaneClosed("code");
  return (
    <>
      {treeClosed && <PaneButton pane="tree" />}
      {hasCode && codeClosed && <PaneButton pane="code" />}
    </>
  );
}
