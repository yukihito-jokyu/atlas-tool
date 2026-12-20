// 関数の木の行に出す文字
import type { ReachedEntry } from "./api-types";
import type { CallRow, Side } from "./call-tree-model";

// パスを読み取れない入口は、登録を書いた場所で示す
// before は、変える前のコードにだけある登録であること（#8）
export type EntryName = Omit<ReachedEntry, "calls"> & { before?: boolean };

export function nameOfEntry({ method, path, file, line, before }: EntryName) {
  const name = [method, path === "" ? `${file}:${line}` : path].filter(Boolean).join(" ");
  return before ? `${name}（変える前の登録）` : name;
}

export function stepText(depth: number) {
  return depth === 1 ? "直接" : `${depth} 段先`;
}

// 段は、図の列と同じ fn.depth から決める。行の深さは、道筋によって段より深くなる
function stepOf({ fn }: CallRow, side: Side) {
  if (fn.depth === 0) {
    return { kind: "selected", text: "選択中" };
  }
  const text = stepText(fn.depth);
  if (side === "callees") {
    return fn.depth > 0 && { kind: "indirect", text: `呼んでいる側 ${text}` };
  }
  return { kind: fn.depth === 1 && !fn.test ? "direct" : "indirect", text };
}

function placeOf({ fn, lines }: CallRow) {
  const more = lines.length > 1 ? ` ほか ${lines.length - 1} 行` : "";
  return `${fn.file}:${lines[0] ?? fn.line}${more}`;
}

export function entryOf(row: Pick<CallRow, "entries">, entries: EntryName[]) {
  const names = row.entries.flatMap((i) => (entries[i] ? [nameOfEntry(entries[i])] : []));
  const more = names.length > 1 ? ` ほか ${names.length - 1}` : "";
  return names.length === 0 ? undefined : { short: `入口 ${names[0]}${more}`, all: `入口 ${names.join("、")}` };
}

function sameText({ same, hidden }: CallRow) {
  if (same === "loop") {
    return "くり返し";
  }
  return same && `${same === "above" ? "上" : "下"}の${hidden ? "閉じた枝" : "行"}と同じ`;
}

export function labelsOf(row: CallRow, side: Side, entries: ReachedEntry[]) {
  const step = stepOf(row, side);
  const entry = entryOf(row, entries);
  const place = placeOf(row);
  const test = row.fn.test ? "テスト" : undefined;
  const same = sameText(row);
  const all = [row.fn.name, entry?.all, test, step && step.text, place, same].filter(Boolean).join(" ");
  // 幅が足りずに省いたものも、行をいくつも呼ぶときの残りも出す
  const title = [row.fn.fullName, `${row.fn.file}:${row.lines.join("、")}`, entry?.all].filter(Boolean).join(" ");
  return { step, entry: entry?.short, place, test, same, all, title };
}
