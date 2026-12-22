// 「入口から見る」の、URL の条件と、メニューの並び
import type { EntryItem, EntryStepItem } from "./api-types";
import { nameOfEntry } from "./call-labels";
import { screenHref } from "./screens";

// 「入口から見る」で選ぶ入口。URL の条件の at（登録の「ファイル:行」）、method、path から作る。file が空なら選ばずに読む
export type EntryChoice = { method: string; path: string; file: string; line: string };

type Registered = Pick<EntryItem, "method" | "path" | "file" | "line">;

// NAV-03。同じパスを別の場所で登録でき、パスもメソッドも空の入口があるので、登録の場所 at と、メソッドとパスで入口を決める
export function entryParams({ method, path, file, line }: Registered) {
  return { at: `${file}:${line}`, method, path };
}

// at が「ファイル:行」の形でなくても、選んだものとして問い合わせ、解析の結果にないと出す。ほかの入口に置き換えない
export function choiceOf(at: string, method: string, path: string): EntryChoice {
  const colon = at.lastIndexOf(":");
  // ファイルの部分が空なら未選択と区別がつかないので、at 全体をファイルとして問い合わせる
  if (colon <= 0) {
    return { method, path, file: at, line: "" };
  }
  return { method, path, file: at.slice(0, colon), line: at.slice(colon + 1) };
}

// ENT-01。同じメソッドとパスの登録がほかにもあれば、登録の場所で見分ける
export function placeAmong(entries: EntryItem[], entry: EntryItem) {
  const twin = entries.some(
    (other) => other !== entry && other.path !== "" && other.method === entry.method && other.path === entry.path,
  );
  return twin ? `${entry.file}:${entry.line}` : "";
}

export function entryHref(project: string, entry: Registered) {
  return screenHref("entry", { project, ...entryParams(entry) });
}

export const unknownPath = "パスを読み取れない入口";

// ENT-01。API はパスの順に並べて返すので、続く同じパスを 1 つにまとめる
export function groupsOf(entries: Array<{ entry: EntryItem; index: number }>) {
  const groups: Array<{ path: string; items: typeof entries }> = [];
  for (const item of entries) {
    const path = item.entry.path === "" ? unknownPath : item.entry.path;
    const last = groups.at(-1);
    if (last?.path === path) {
      last.items.push(item);
    } else {
      groups.push({ path, items: [item] });
    }
  }
  return groups;
}

export function matchesEntry(entry: EntryItem, text: string) {
  const wanted = text.trim().toLowerCase();
  return `${nameOfEntry(entry)} ${entry.handler.name}`.toLowerCase().includes(wanted);
}

// 初めに見せる行。画面案のとおり、受け付ける関数の行にする。受け付ける関数がわからなければ、初めの行にする
export function firstStepOf(entry: EntryItem, steps: EntryStepItem[]) {
  const handler = steps.find(
    ({ fn, callFile, callLine }) =>
      fn.fullName === entry.handler.fullName && callFile === entry.file && callLine === entry.line,
  );
  return handler ?? steps[0];
}

export function stepParams({ fn }: EntryStepItem) {
  return { file: fn.file, function: fn.fullName, line: String(fn.line) };
}

// ENT-05。関数の数。同じ関数の 2 回目の行（ENT-06）は数えない
export function functionCount(steps: EntryStepItem[]) {
  return steps.filter(({ first }) => first === 0).length;
}
