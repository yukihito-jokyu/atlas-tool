import { flushSync } from "react-dom";

import { FileCode } from "./file-code";
import { FileTree } from "./file-tree";
import { CloseLeftIcon, OpenRightIcon } from "./icons";
import { setPaneClosed, usePaneClosed } from "./panes";
import type { Pane } from "./panes";
import { Reloadable } from "./state-view";

const labels: Record<Pane, { close: string; open: string }> = {
  tree: { close: "ファイルの一覧をたたむ", open: "ファイルの一覧を開く" },
  code: { close: "コードを閉じる", open: "コードを開く" },
};

// MAP-03、MAP-04。画面案のとおり、開いている間は欄の右上に閉じるボタンを、閉じている間は見出しの左に開くボタンを出す
function PaneButton({ pane }: { pane: Pane }) {
  const closed = usePaneClosed(pane);
  const id = `pane-button-${pane}`;

  function toggle() {
    flushSync(() => setPaneClosed(pane, !closed));
    // 押したボタンは消えるので、代わりに出たボタンへフォーカスを移す
    document.querySelector<HTMLElement>(`#${id}`)?.focus();
  }

  return (
    <button
      id={id}
      type="button"
      className={closed ? "pane-open" : "pane-close"}
      aria-expanded={!closed}
      aria-label={closed ? undefined : labels[pane].close}
      onClick={toggle}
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

export function CodePane({ file }: { file: string }) {
  const closed = usePaneClosed("code");
  return (
    <div className="connections-code" hidden={closed}>
      {!closed && <PaneButton pane="code" />}
      {/* ファイルを選び直したら、読み終えるまで前のコードを出さない */}
      <Reloadable key={file} view={FileCode} />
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
