// 差分の応答を、画面に並べる行と文に直す
import type { ChangedFileItem, ChangedFunction, DiffHunk, DiffLine, FileDiffResponse } from "./api-types";

// 変わっていない行と足した行は後の番号、消した行は前の番号で出す。gap は、離れた所の間にある、出していない行の数
export type DiffRow = { line: DiffLine; n: number } | { gap: number } | { omitted: number };

function linesOf({ old: firstOld, new: firstNew, lines }: DiffHunk) {
  let old = firstOld;
  let current = firstNew;
  const rows = (lines ?? []).map((line): DiffRow => {
    const n = line.kind === "deleted" ? old : current;
    old += line.kind === "added" ? 0 : 1;
    current += line.kind === "deleted" ? 0 : 1;
    return { line, n };
  });
  return { rows, next: current };
}

export function rowsOf({ hunks, omitted }: FileDiffResponse) {
  const rows: DiffRow[] = [];
  let next = Infinity;
  for (const hunk of hunks ?? []) {
    if (hunk.new > next) {
      rows.push({ gap: hunk.new - next });
    }
    const found = linesOf(hunk);
    // 20 万行を引数に広げると、呼び出しの上限を超える
    for (const row of found.rows) {
      rows.push(row);
    }
    ({ next } = found);
  }
  if (omitted > 0) {
    rows.push({ omitted });
  }
  return rows;
}

export function textOf({ tokens }: DiffLine) {
  return (tokens ?? []).map(({ text }) => text).join("");
}

// 改行が CRLF の行に印を付けるか。変えた行の改行がどれも同じなら、見分ける役に立たない
export function marksLineEnds(rows: DiffRow[]) {
  const ends = new Set(
    rows.flatMap((row) => ("line" in row && row.line.kind !== "same" ? [row.line.cr === true] : [])),
  );
  return ends.size > 1;
}

const kinds: Record<string, string> = {
  file: "ファイル",
  executable: "ファイル",
  symlink: "シンボリックリンク",
  submodule: "サブモジュール",
};

function changesText({ status, oldPath }: ChangedFileItem, { before, after }: FileDiffResponse) {
  if (status === "type") {
    return `${kinds[before] ?? before}を${kinds[after] ?? after}に変えました。前の中身をすべて消し、後の中身をすべて足したものとして出しています。`;
  }
  const renamed = status === "renamed" ? `${oldPath} から名前を変えました。` : "";
  if (before === "file" && after === "executable") {
    return `${renamed}実行できるようにしました。`;
  }
  return before === "executable" && after === "file" ? `${renamed}実行できないようにしました。` : renamed;
}

function contentText(file: ChangedFileItem, { hunks }: FileDiffResponse) {
  if (file.binary) {
    return "文字のファイルではないので、差分を出せません。";
  }
  if ((hunks ?? []).length > 0) {
    return "";
  }
  return file.status === "added" || file.status === "deleted" ? "空のファイルです。" : "中身は変えていません。";
}

// 行だけではわからないこと
export function notesOf(file: ChangedFileItem, diff: FileDiffResponse, shown: number) {
  const sides = new Set([diff.before, diff.after]);
  const text = [
    changesText(file, diff),
    contentText(file, diff),
    sides.has("symlink") ? "リンクの中身は、指す先の名前です。" : "",
    sides.has("submodule") ? "サブモジュールの中身は、指すコミットです。" : "",
  ].join("");
  return [
    text,
    diff.replaced ? "UTF-8 でない文字を「�」に置き換えています。同じに見える行でも、中身が違うことがあります。" : "",
    diff.omitted > 0
      ? `差分が大きいので、初めの ${shown.toLocaleString()} 行だけを出しています。残りの ${diff.omitted.toLocaleString()} 行は出していません。`
      : "",
  ].filter((note) => note !== "");
}

export function howChanged({ status, oldName, otherFile, line }: ChangedFunction) {
  if (otherFile !== undefined) {
    return line === undefined ? `${otherFile} へ移した` : `${otherFile} から移した`;
  }
  if (oldName !== undefined) {
    return `${oldName} から変更`;
  }
  return { added: "追加", deleted: "削除" }[status] ?? "";
}

export function functionTexts(functions: ChangedFunction[]) {
  return functions.map((fn) => {
    const how = howChanged(fn);
    return { name: fn.name, how: how && `（${how}）` };
  });
}

// func の行にある、変更した関数の名前の、後の行と前の行からの引き方。レシーバの型は除く
export function namesByLine(functions: ChangedFunction[]) {
  const news = new Map<number, string>();
  const olds = new Map<number, string>();
  for (const { name, oldName, line, oldLine } of functions) {
    if (line !== undefined) {
      news.set(line, name.slice(name.lastIndexOf(".") + 1));
    }
    if (oldLine !== undefined) {
      const before = oldName ?? name;
      olds.set(oldLine, before.slice(before.lastIndexOf(".") + 1));
    }
  }
  return { news, olds };
}

// text が name の関数の宣言で始まっていれば、名前の前、名前、後に分ける
export function splitName(text: string, name: string | undefined) {
  const head = /^\s*func\s*(?:\([^)]*\)\s*)?/u.exec(text)?.[0];
  if (name === undefined || head === undefined || !text.startsWith(name, head.length)) {
    return null;
  }
  const end = head.length + name.length;
  return { before: head, name, after: text.slice(end) };
}
