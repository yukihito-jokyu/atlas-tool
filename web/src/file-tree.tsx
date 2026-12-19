import { useCallback, useId, useMemo, useState } from "react";
import type { KeyboardEvent } from "react";

import { fetchFiles } from "./api";
import type { FileItem } from "./api-types";
import { buildTree, initiallyOpen, visibleRows } from "./file-tree-model";
import type { FolderNode, Row } from "./file-tree-model";
import { ChevronIcon, FileIcon, FolderIcon, SearchIcon } from "./icons";
import { useLoaded } from "./loaded";
import { setScreenParams, useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";
import { usePlacement, useWindow } from "./virtual-rows";

// 行の高さを決めておき、見えている行と前後の数行だけを描く（NFR-01）
const rowHeight = 40;
const overscan = 8;
// 画面案の、深さ 1 段ごとの字下げと、最初の行の左の余白
const indent = 24;
const rowStart = 8;

// 前のファイルで選んでいた関数と行は、別のファイルに使わない。関数の単位なら、単位を変えずに、そのファイルの関数を選ばせる
function openFile(path: string, unit: string) {
  setScreenParams({ unit: unit === "function" ? unit : "file", file: path, function: "", line: "" });
}

const feet: Record<string, string> = {
  file: "ファイルを押すと、選び直します。",
  function: "ファイルを押すと、その中の関数を選びます。",
};

function sizeOf(row: Row) {
  const { node } = row;
  if (node.kind === "folder") {
    return { label: `${node.files}ファイル`, shown: node.files.toLocaleString() };
  }
  const label = node.test ? `テスト · 関数 ${node.functions}` : `関数 ${node.functions}`;
  return { label, shown: label };
}

type RowProps = { row: Row; index: number; id: string; active: boolean; current: boolean };

function TreeRow({ row, index, id, active, current }: RowProps) {
  const { node } = row;
  const size = sizeOf(row);
  let icon = <FileIcon />;
  if (node.kind === "folder") {
    icon = row.expanded ? <ChevronIcon /> : <FolderIcon />;
  }
  return (
    <div
      id={id}
      role="treeitem"
      aria-label={`${node.name} ${size.label}`}
      aria-level={row.level}
      aria-setsize={row.setSize}
      aria-posinset={row.posInSet}
      aria-expanded={node.kind === "folder" ? row.expanded : undefined}
      aria-selected={active}
      // 選んでいるファイル。aria-selected はキーボードで動く行に使うので、別の印にする
      aria-current={current || undefined}
      data-index={index}
      className="tree-row"
      style={{ top: index * rowHeight, paddingLeft: (row.level - 1) * indent + rowStart }}
    >
      {icon}
      <span className="tree-name">{node.name}</span>
      <span className="tree-size">{size.shown}</span>
    </div>
  );
}

function parentIndex(rows: Row[], index: number) {
  const level = rows[index]?.level ?? 1;
  for (let i = index - 1; i >= 0; i -= 1) {
    if ((rows[i]?.level ?? 0) < level) {
      return i;
    }
  }
  return index;
}

type Keys = {
  rows: Row[];
  index: number;
  unit: string;
  move: (to: number) => void;
  toggle: (folder: FolderNode) => void;
};

// WAI-ARIA の tree の決まり。←→ で開閉し、開いていれば子へ、閉じていれば親へ移る
function handleKey(key: string, { rows, index, unit, move, toggle }: Keys) {
  const row = rows[index];
  if (row === undefined) {
    return false;
  }
  const { node } = row;
  const actions: Record<string, () => void> = {
    ArrowDown: () => move(Math.min(rows.length - 1, index + 1)),
    ArrowUp: () => move(Math.max(0, index - 1)),
    Home: () => move(0),
    End: () => move(rows.length - 1),
    ArrowRight: () => {
      if (node.kind === "folder" && !row.expanded) {
        toggle(node);
      } else if (node.kind === "folder" && (rows[index + 1]?.level ?? 0) > row.level) {
        move(index + 1);
      }
    },
    ArrowLeft: () => (node.kind === "folder" && row.expanded ? toggle(node) : move(parentIndex(rows, index))),
    Enter: () => (node.kind === "folder" ? toggle(node) : openFile(node.path, unit)),
  };
  const action = actions[key];
  action?.();
  return action !== undefined;
}

function reveal(element: HTMLElement, index: number) {
  const top = index * rowHeight;
  if (top < element.scrollTop) {
    element.scrollTo({ top });
  } else if (top + rowHeight > element.scrollTop + element.clientHeight) {
    element.scrollTo({ top: top + rowHeight - element.clientHeight });
  }
}

// ファイルの単位で選んでいるファイルの親を開く。開いたフォルダは、木の中でだけ持つ
function ancestorsOf(path: string) {
  const parts = path.split("/").slice(0, -1);
  return parts.map((_, i) => parts.slice(0, i + 1).join("/"));
}

function Tree({ root, query, current, unit }: { root: FolderNode; query: string; current: string; unit: string }) {
  const [open, setOpen] = useState(() => new Set([...initiallyOpen(root), ...ancestorsOf(current)]));
  const [activePath, setActivePath] = useState(current);
  const [revealed, setRevealed] = useState(current);
  // 図の箱でほかのフォルダのファイルを選び直したときも、そのファイルの親を開いて見せる
  if (revealed !== current) {
    setRevealed(current);
    setOpen((before) => new Set([...before, ...ancestorsOf(current)]));
    setActivePath(current);
  }
  const rows = useMemo(() => visibleRows(root, open, query), [root, open, query]);
  const { element, setElement, first, last, onScroll, visible } = useWindow(rows.length, rowHeight, overscan);
  const idPrefix = useId();
  const found = rows.findIndex((row) => row.node.path === activePath);
  const active = Math.max(found, 0);

  const toggle = useCallback((folder: FolderNode) => {
    setActivePath(folder.path);
    setOpen((before) => {
      const next = new Set(before);
      if (!next.delete(folder.path)) {
        next.add(folder.path);
      }
      return next;
    });
  }, []);

  const revealFound = useCallback(() => {
    if (element !== null && found >= 0) {
      reveal(element, found);
    }
  }, [found, element]);
  usePlacement(element, visible, revealFound);

  if (rows.length === 0) {
    return (
      <p className="tree-empty">
        {query === ""
          ? "解析した Go のファイルがありません。"
          : `「${query}」を名前に含むフォルダはありません。文字を減らすか、消してください。`}
      </p>
    );
  }

  function onKeyDown(event: KeyboardEvent) {
    let target = active;
    const move = (to: number) => {
      target = to;
      setActivePath(rows[to]?.node.path ?? "");
    };
    if (handleKey(event.key, { rows, index: active, unit, move, toggle })) {
      event.preventDefault();
      // 選んだ行が変わらないキーでも、ホイールで離れた行へ戻す
      if (element !== null) {
        reveal(element, target);
      }
    }
  }

  function onClick(index: number) {
    const node = rows[index]?.node;
    if (node?.kind === "folder") {
      toggle(node);
    } else if (node !== undefined) {
      openFile(node.path, unit);
    }
  }

  const shown = [];
  for (let i = first; i < last; i += 1) {
    shown.push(i);
  }
  // キーボードで選んでいる行は、範囲の外でも描き、aria-activedescendant の先を残す
  if (active < first || active >= last) {
    shown.push(active);
  }

  return (
    <div
      ref={setElement}
      role="tree"
      aria-label="フォルダとファイル"
      tabIndex={0}
      aria-activedescendant={`${idPrefix}-${active}`}
      className="tree"
      onScroll={onScroll}
      onKeyDown={onKeyDown}
      onClick={(event) => {
        const index = (event.target as HTMLElement).closest<HTMLElement>(".tree-row")?.dataset.index;
        if (index !== undefined) {
          onClick(Number(index));
        }
      }}
    >
      <div className="tree-sizer" style={{ height: rows.length * rowHeight }} />
      {shown.map((i) => {
        const row = rows[i];
        return row === undefined ? null : (
          <TreeRow
            key={row.node.path}
            row={row}
            index={i}
            id={`${idPrefix}-${i}`}
            active={i === active}
            current={row.node.path === current}
          />
        );
      })}
    </div>
  );
}

function TreePanel({
  project,
  files,
  current,
  unit,
}: {
  project: string;
  files: FileItem[];
  current: string;
  unit: string;
}) {
  const root = useMemo(() => buildTree(files), [files]);
  const [query, setQuery] = useState("");
  const packages = new Set(files.map((file) => file.path.split("/").slice(0, -1).join("/"))).size;

  return (
    <>
      <div className="tree-head">
        <b>{project}</b>
        <span>
          {packages.toLocaleString()}パッケージ · {files.length.toLocaleString()}ファイル
        </span>
      </div>
      <label className="tree-filter">
        <SearchIcon />
        <input
          type="search"
          aria-label="フォルダを絞る"
          placeholder="フォルダを絞る"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      </label>
      <Tree root={root} query={query.trim()} current={current} unit={unit} />
      <p className="tree-foot">{feet[unit] ?? "ファイルを押すと、ファイルの単位に切り替えます。"}</p>
    </>
  );
}

// DIR-02、DIR-05。画面案のとおり、図の左に置く
export function FileTree({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [unit] = useScreenParam("unit", "", () => true);
  const [file] = useScreenParam("file", "", () => true);
  const load = useCallback(async () => await fetchFiles(project), [project]);
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="フォルダとファイルを読み込んでいます">
        <span className="tree-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="フォルダとファイルを読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  const current = Object.hasOwn(feet, unit) ? file : "";
  return state.value === null ? null : (
    <TreePanel project={project} files={state.value.files} current={current} unit={unit} />
  );
}
