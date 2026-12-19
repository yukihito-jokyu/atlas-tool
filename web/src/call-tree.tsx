// FUN-02。画面案 Fin-FunctionTree
import { useMemo } from "react";
import type { CSSProperties } from "react";

import type { FunctionMapResponse, ReachedEntry } from "./api-types";
import type { Branches } from "./call-branches";
import { labelsOf } from "./call-labels";
import { ancestorsOf, branchesOf, callRows, visibleRows } from "./call-tree-model";
import type { CallRow, Side } from "./call-tree-model";
import { ChevronIcon } from "./icons";
import { Name } from "./map-parts";
import { useCallSide, useImpactView } from "./map-views";
import { setScreenParams } from "./screens";
import { VirtualTree } from "./virtual-tree";

const rowHeight = 44;
// 字下げを止める深さ。この先は、段を数で出す
const maxIndent = 6;

const sides: Array<{ value: Side; label: string }> = [
  { value: "callers", label: "呼んでいる側" },
  { value: "callees", label: "呼ばれる側" },
];

function Badge({ kind, text }: { kind: string; text: string }) {
  return (
    <span className="call-badge" data-kind={kind}>
      {text}
    </span>
  );
}

type RowProps = {
  row: CallRow;
  side: Side;
  entries: ReachedEntry[];
  props: { "data-index": number };
};

function Row({ row, side, entries, props }: RowProps) {
  const { fn, level, expanded } = row;
  const { step, entry, place, test, same, all } = labelsOf(row, side, entries);
  const style: CSSProperties & { "--indent": number } = {
    top: props["data-index"] * rowHeight,
    "--indent": Math.min(level - 1, maxIndent),
  };

  return (
    <div
      {...props}
      className="tree-row call-row"
      aria-label={all}
      aria-current={level === 1 || undefined}
      title={`${fn.fullName} ${fn.file}:${row.lines.join("、")}`}
      data-path={row.id}
      style={style}
    >
      <span className="call-toggle">{expanded !== undefined && <ChevronIcon />}</span>
      {level - 1 > maxIndent && <span className="call-level">{level - 1} 段目</span>}
      <b className="call-name">{fn.name}</b>
      <span className="call-place">
        <Name dir={place} />
      </span>
      {entry && <Badge kind="entry" text={entry} />}
      {test && <Badge kind="test" text={test} />}
      {step && <Badge {...step} />}
      {same && <span className="call-note">{same}</span>}
    </div>
  );
}

function NoCalls({ name, side }: { name: string; side: Side }) {
  return (
    <p className="call-none">
      {side === "callers"
        ? `${name} を呼んでいる関数は見つかりませんでした。`
        : `${name} が呼ぶ関数は、このリポジトリの中に見つかりませんでした。`}
    </p>
  );
}

// follow は、木の行で選び直すことを知らせる
export function CallTree({
  data,
  name,
  branches: { closed, active },
  setBranches,
  follow,
}: {
  data: FunctionMapResponse;
  name: string;
  branches: Branches;
  setBranches: (next: Branches) => void;
  follow: () => void;
}) {
  const [side, setSide] = useCallSide();
  const [impact] = useImpactView();
  const all = useMemo(() => callRows(data, side), [data, side]);
  const rows = useMemo(() => visibleRows(all, closed), [all, closed]);
  const closable = useMemo(() => branchesOf(all), [all]);
  const isAllClosed = closable.every((id) => closed.has(id));

  function toggle({ id, key }: CallRow) {
    const next = new Set(closed);
    if (!next.delete(id)) {
      next.add(id);
    }
    setBranches({ closed: next, active: key });
  }

  function select({ fn, level }: CallRow) {
    if (level > 1) {
      follow();
    }
    setScreenParams({ file: fn.file, function: fn.fullName, line: String(fn.line) });
  }

  // 子を出している行へ移る
  function jump(row: CallRow) {
    const home = all[row.home];
    if (row.same !== undefined && home !== undefined) {
      const opened = new Set([...ancestorsOf(all, row.home), home.id]);
      setBranches({ closed: new Set([...closed].filter((id) => !opened.has(id))), active: home.key });
    }
  }

  function press(row: CallRow, target: Element) {
    if (row.expanded !== undefined && target.closest(".call-toggle") !== null) {
      toggle(row);
    } else if (target.closest(".call-note") === null) {
      select(row);
    } else {
      jump(row);
    }
  }

  return (
    <div className="call-tree" data-colored={impact === "show" || undefined}>
      <div className="call-tree-head">
        <fieldset className="unit-switch">
          <legend>木の向き</legend>
          {sides.map(({ value, label }) => (
            <button key={value} type="button" aria-pressed={value === side} onClick={() => setSide(value)}>
              {label}
            </button>
          ))}
        </fieldset>
        {closable.length > 0 && (
          <button
            type="button"
            className="call-all"
            onClick={() => setBranches({ closed: new Set(isAllClosed ? [] : closable), active })}
          >
            {isAllClosed ? "すべて開く" : "すべて閉じる"}
          </button>
        )}
      </div>
      <VirtualTree
        label="呼び出しの木"
        rows={rows}
        rowHeight={rowHeight}
        found={rows.findIndex(({ key }) => key === active)}
        onMove={({ key }) => setBranches({ closed, active: key })}
        onToggle={toggle}
        onEnter={select}
        onPress={press}
        onNext={jump}
        renderRow={(row, props) => (
          <Row key={row.key} row={row} side={side} entries={data.entries ?? []} props={props} />
        )}
      />
      {all.length === 1 && <NoCalls name={name} side={side} />}
    </div>
  );
}
