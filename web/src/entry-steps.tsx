// ENT-02〜ENT-06。画面案 Fin-Entry の「呼ばれる順」
import { useMemo, useState } from "react";
import type { CSSProperties } from "react";

import type { EntryStepItem } from "./api-types";
import { VirtualTree } from "./virtual-tree";
import type { TreeItem } from "./virtual-tree";

const rowHeight = 48;
// 関数の木（FUN-02）と同じく、字下げを止める深さ。この先は、深さを数で出す
const maxIndent = 6;

type Row = EntryStepItem & TreeItem;

function placeOf({ callFile, callLine }: EntryStepItem) {
  return `${callFile}:${callLine}`;
}

function sameText({ first }: EntryStepItem) {
  return first > 0 ? `${first} と同じ` : undefined;
}

// 支援技術に、同じ親の中で何番目かを伝える。親は、上にある、1 段浅い行
function rowsOf(steps: EntryStepItem[]): Row[] {
  const sizes = new Map<number, number>();
  const parents: number[] = [];
  const positions = steps.map(({ depth }, i) => {
    parents.length = depth;
    const parent = parents.at(-1) ?? -1;
    const position = (sizes.get(parent) ?? 0) + 1;
    sizes.set(parent, position);
    parents.push(i);
    return { parent, position };
  });
  return steps.map((step, i) => {
    const { parent, position } = positions[i] ?? { parent: -1, position: 1 };
    return {
      ...step,
      level: step.depth + 1,
      setSize: sizes.get(parent) ?? 1,
      posInSet: position,
      expanded: undefined,
    };
  });
}

// selected は、左にコードを出している行の番号。なければ -1
export function EntrySteps({
  steps,
  selected,
  onSelect,
}: {
  steps: EntryStepItem[];
  selected: number;
  onSelect: (step: EntryStepItem) => void;
}) {
  const [active, setActive] = useState(-1);
  const rows = useMemo(() => rowsOf(steps), [steps]);
  const found = active >= 0 ? active : selected;

  function select(row: Row) {
    setActive(row.number - 1);
    onSelect(row);
  }

  return (
    <VirtualTree
      label="呼ばれる順"
      rows={rows}
      rowHeight={rowHeight}
      found={found}
      onMove={(row) => setActive(row.number - 1)}
      onEnter={select}
      onPress={select}
      // ENT-06。2 回目の行から、中を並べた初めの行へ移る
      onNext={(row) => {
        if (row.first > 0) {
          setActive(row.first - 1);
        }
      }}
      renderRow={(row, props) => {
        const style: CSSProperties & { "--indent": number } = {
          top: props["data-index"] * rowHeight,
          "--indent": Math.min(row.depth, maxIndent),
        };
        const place = placeOf(row);
        const same = sameText(row);
        return (
          <div
            key={row.number}
            {...props}
            className="tree-row entry-row"
            aria-current={row.number - 1 === selected || undefined}
            aria-label={[row.number, row.fn.name, row.comment, place, same].filter(Boolean).join(" ")}
            title={[row.fn.fullName, place, row.comment].filter(Boolean).join(" ")}
            style={style}
          >
            {row.depth > maxIndent && <span className="entry-level">深さ {row.depth}</span>}
            <span className="entry-number">{row.number}</span>
            <b className="entry-name">{row.fn.name}</b>
            <span className="entry-comment">{row.comment}</span>
            {same && <span className="entry-same">{same}</span>}
            <span className="entry-place">{place}</span>
          </div>
        );
      }}
    />
  );
}
