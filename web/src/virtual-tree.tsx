// 見えている行だけを描く木。ファイルの一覧（DIR-02）と、関数の木（FUN-02）が共有する
import { useCallback, useId } from "react";
import type { KeyboardEvent, ReactNode } from "react";

import { usePlacement, useWindow } from "./virtual-rows";

const overscan = 8;

// expanded は、開閉できない行では undefined にする
export type TreeItem = { level: number; setSize: number; posInSet: number; expanded: boolean | undefined };

type Keys<T> = {
  rows: T[];
  index: number;
  move: (to: number) => void;
  toggle?: (row: T) => void;
  enter: (row: T) => void;
  next?: (row: T) => void;
};

function parentIndex(rows: TreeItem[], index: number) {
  const level = rows[index]?.level ?? 1;
  for (let i = index - 1; i >= 0; i -= 1) {
    if ((rows[i]?.level ?? 0) < level) {
      return i;
    }
  }
  return index;
}

// WAI-ARIA の tree の決まり。←→ で開閉し、開いていれば子へ、閉じていれば親へ移る
function handleKey<T extends TreeItem>(key: string, { rows, index, move, toggle, enter, next }: Keys<T>) {
  const row = rows[index];
  if (row === undefined) {
    return false;
  }
  const actions: Record<string, () => void> = {
    ArrowDown: () => move(Math.min(rows.length - 1, index + 1)),
    ArrowUp: () => move(Math.max(0, index - 1)),
    Home: () => move(0),
    End: () => move(rows.length - 1),
    ArrowRight: () => {
      if (row.expanded === false) {
        toggle?.(row);
      } else if (row.expanded === true && (rows[index + 1]?.level ?? 0) > row.level) {
        move(index + 1);
      } else if (row.expanded === undefined) {
        next?.(row);
      }
    },
    ArrowLeft: () => (row.expanded === true ? toggle?.(row) : move(parentIndex(rows, index))),
    Enter: () => enter(row),
  };
  const action = actions[key];
  action?.();
  return action !== undefined;
}

function reveal(element: HTMLElement, index: number, rowHeight: number) {
  const top = index * rowHeight;
  if (top < element.scrollTop) {
    element.scrollTo({ top });
  } else if (top + rowHeight > element.scrollTop + element.clientHeight) {
    element.scrollTo({ top: top + rowHeight - element.clientHeight });
  }
}

// role が treeitem の行に付けるもの。行には .tree-row を付ける
function itemProps(row: TreeItem, { id, index, active }: { id: string; index: number; active: boolean }) {
  return {
    id,
    role: "treeitem",
    "aria-level": row.level,
    "aria-setsize": row.setSize,
    "aria-posinset": row.posInSet,
    "aria-expanded": row.expanded,
    "aria-selected": active,
    "data-index": index,
  } as const;
}

type ItemProps = ReturnType<typeof itemProps>;

// found は、キーボードで選んでいる行の番号。なければ負の数にし、初めの行を選んでいるとする。
// 行の高さ rowHeight を決めておき、見えている行と前後の数行だけを描く（NFR-01）
export function VirtualTree<T extends TreeItem>({
  label,
  rows,
  rowHeight,
  found,
  onMove,
  onToggle,
  onEnter,
  onPress,
  onNext,
  renderRow,
}: {
  label: string;
  rows: T[];
  rowHeight: number;
  found: number;
  onMove: (row: T) => void;
  // 開閉する行がなければ、渡さない
  onToggle?: (row: T) => void;
  onEnter: (row: T) => void;
  onPress: (row: T, target: Element) => void;
  // 開閉できない行で、→ を押したとき
  onNext?: (row: T) => void;
  renderRow: (row: T, props: ItemProps) => ReactNode;
}) {
  const { element, setElement, first, last, onScroll, visible } = useWindow(rows.length, rowHeight, overscan);
  const idPrefix = useId();
  const active = Math.max(found, 0);

  const revealFound = useCallback(() => {
    if (element !== null && found >= 0) {
      reveal(element, found, rowHeight);
    }
  }, [found, element, rowHeight]);
  usePlacement(element, visible, revealFound);

  function onKeyDown(event: KeyboardEvent) {
    let target = active;
    const move = (to: number) => {
      target = to;
      const row = rows[to];
      if (row !== undefined) {
        onMove(row);
      }
    };
    if (handleKey(event.key, { rows, index: active, move, toggle: onToggle, enter: onEnter, next: onNext })) {
      event.preventDefault();
      // 選んだ行が変わらないキーでも、ホイールで離れた行へ戻す
      if (element !== null) {
        reveal(element, target, rowHeight);
      }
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
      aria-label={label}
      tabIndex={0}
      aria-activedescendant={`${idPrefix}-${active}`}
      className="tree"
      onScroll={onScroll}
      onKeyDown={onKeyDown}
      onClick={(event) => {
        const target = event.target as Element;
        const row = rows[Number(target.closest<HTMLElement>(".tree-row")?.dataset.index)];
        if (row !== undefined) {
          onPress(row, target);
        }
      }}
    >
      <div className="tree-sizer" style={{ height: rows.length * rowHeight }} />
      {shown.map((i) => {
        const row = rows[i];
        return row && renderRow(row, itemProps(row, { id: `${idPrefix}-${i}`, index: i, active: i === active }));
      })}
    </div>
  );
}
