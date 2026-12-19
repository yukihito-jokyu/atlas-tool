// 関数の木（#80）の行を、関数の図と同じ答えから決める
import type { FunctionMapResponse, MapFunction } from "./api-types";
import { idOf } from "./function-map-model";
import type { TreeItem } from "./virtual-tree";

export type Side = "callers" | "callees";

// 行の並びは、すべて開いたときのもの。1 つの呼び出しが 1 行になる。道筋をすべて広げると行が指数的に増えるので、
// 子は、関数ごとに 1 つの行（home）にだけ出す
export type CallRow = TreeItem & {
  key: string;
  // fn の idOf
  id: string;
  fn: MapFunction;
  // 呼んでいる側では、親を呼ぶ行。ほかは、関数の始まる行
  lines: number[];
  // この呼び出しで登録する入口の、entries の番号
  entries: number[];
  // 自分の枝の、次の行の番号
  end: number;
  home: number;
  // home がほかの行で、見分けが要るときの、その行のある所。loop は、自分の枝の中に戻ること
  same?: "loop" | "above" | "below";
  // home が、閉じた枝の中にある
  hidden?: boolean;
};

type Child = { index: number; fn: MapFunction; lines: number[]; entries: number[] };

function entriesByCall({ entries }: FunctionMapResponse) {
  const byCall = new Map<number, number[]>();
  for (const [i, { calls }] of (entries ?? []).entries()) {
    for (const call of calls ?? []) {
      byCall.set(call, [...(byCall.get(call) ?? []), i]);
    }
  }
  return byCall;
}

// 呼んでいる側の段を持つ関数ごとに、呼ぶ関数を集める
function callersByCallee(data: FunctionMapResponse) {
  const functions = data.functions ?? [];
  const registered = entriesByCall(data);
  const callers = new Map<number, Child[]>(functions.flatMap(({ depth }, i) => (depth < 0 ? [] : [[i, []]])));
  for (const [number, { from, to, lines }] of (data.calls ?? []).entries()) {
    const fn = functions[from];
    if (fn !== undefined) {
      callers.get(to)?.push({ index: from, fn, lines: lines ?? [], entries: registered.get(number) ?? [] });
    }
  }
  return callers;
}

// 呼ばれる側は、図と同じく、選んだ関数がじかに呼ぶものだけ
function calleesOfSelected({ functions, calls }: FunctionMapResponse) {
  const callees = (calls ?? []).flatMap(({ from, to }): Child[] => {
    const fn = functions?.[to];
    return from === 0 && fn !== undefined ? [{ index: to, fn, lines: [fn.line], entries: [] }] : [];
  });
  return new Map([[0, callees]]);
}

function sameOf(row: CallRow, index: number, home: CallRow | undefined): CallRow["same"] {
  if (home === undefined || row.home === index || (home.expanded === undefined && home.level === row.level)) {
    return undefined;
  }
  if (row.home > index) {
    return "below";
  }
  return index < home.end ? "loop" : "above";
}

export function callRows(data: FunctionMapResponse, side: Side): CallRow[] {
  const [selected] = data.functions ?? [];
  if (selected === undefined) {
    return [];
  }
  const children = side === "callers" ? callersByCallee(data) : calleesOfSelected(data);
  const homes = new Map<number, number>();
  const rows: CallRow[] = [];
  // 数千段でも関数の呼び出しを重ねないよう、たどっている行を積んで回す
  const open: Array<{ row: CallRow; children: Child[]; next: number }> = [];

  function add({ index, fn, lines, entries }: Child, place: { level: number; setSize: number; posInSet: number }) {
    const id = idOf(fn);
    const key = `${side}\n${id}\n${open.at(-1)?.row.id ?? ""}`;
    // home には、後で関数の番号から行の番号を入れる
    const row: CallRow = { ...place, key, id, fn, lines, entries, expanded: undefined, end: 0, home: index };
    // 段は最も近い道筋の数なので、どの関数にも、親が 1 段手前の行が 1 つはある
    if (!homes.has(index) && (side === "callees" || fn.depth === place.level - 1)) {
      const own = children.get(index) ?? [];
      homes.set(index, rows.length);
      row.expanded = own.length > 0 ? true : undefined;
      open.push({ row, children: own, next: 0 });
    }
    rows.push(row);
  }

  add({ index: 0, fn: selected, lines: [selected.line], entries: [] }, { level: 1, setSize: 1, posInSet: 1 });
  for (let at = open.at(-1); at !== undefined; at = open.at(-1)) {
    const child = at.children[at.next];
    if (child === undefined) {
      at.row.end = rows.length;
      open.pop();
    } else {
      at.next += 1;
      add(child, { level: at.row.level + 1, setSize: at.children.length, posInSet: at.next });
    }
  }

  for (const [i, row] of rows.entries()) {
    row.home = homes.get(row.home) ?? 0;
    row.same = sameOf(row, i, rows[row.home]);
  }
  return rows;
}

// closed は、閉じた枝の id
export function visibleRows(rows: CallRow[], closed: Set<string>) {
  const visible: CallRow[] = [];
  const shown = new Set<number>();
  let next = 0;
  for (const [i, row] of rows.entries()) {
    if (i >= next) {
      const isClosed = row.expanded === true && closed.has(row.id);
      shown.add(i);
      visible.push(isClosed ? { ...row, expanded: false } : row);
      next = isClosed ? row.end : i + 1;
    }
  }
  for (const [i, row] of visible.entries()) {
    if (!shown.has(row.home)) {
      visible[i] = { ...row, hidden: true };
    }
  }
  return visible;
}

// 「すべて閉じる」で閉じる枝。選んだ関数は開いておき、じかに呼ぶ関数を残す
export function branchesOf(rows: CallRow[]) {
  return rows.flatMap(({ id, expanded }, i) => (i > 0 && expanded === true ? [id] : []));
}

// index の行が見えるように、開く枝
export function ancestorsOf(rows: CallRow[], index: number) {
  return rows.slice(0, index).flatMap(({ id, end }) => (end > index ? [id] : []));
}
