// REP-01、REP-02。PR に貼る報告。画面の下書きと、写す Markdown を、同じ並びから作るので、2 つは食い違わない
import type {
  ChangedFunction,
  ChangeEntry,
  ChangePlace,
  ChangesResponse,
  DiffLine,
  FileDiffResponse,
} from "./api-types";
import { nameOfEntry } from "./call-labels";
import { filesOf, shownFilesOf } from "./changes-test-files";
import { unreadableGroups } from "./changes-unreadable";
import { textOf } from "./diff-rows";
import type { Loaded } from "./loaded";
import { cutOf } from "./map-views";

// 解析したコードから来る名前と場所は、すべてコードの書式にする。<、*、_、[ を、GitHub が HTML や強調として読まない
export type Inline = { kind: "text" | "code"; value: string };
export type Block =
  | { kind: "title"; text: string }
  | { kind: "heading"; text: string }
  | { kind: "paragraph"; inlines: Inline[] }
  | { kind: "list"; items: Inline[][] }
  | { kind: "command"; value: string }
  | { kind: "diff"; lines: string[] };

// REP-02。含める内容。excerpt は、抜粋を含めないときは undefined にする
export type FileExcerpt = { file: string; diff: FileDiffResponse | null };
export type ReportOptions = { tested: boolean; entries: boolean; excerpt: Loaded<FileExcerpt[]> | undefined };
export const defaultOptions: ReportOptions = { tested: true, entries: true, excerpt: undefined };

// 抜粋は、GitHub のコメントの上限（65,536 文字）に収まるよう、ファイル、行、行の長さを切る
export const excerptFiles = 3;
const excerptLines = 30;
const excerptWidth = 200;

const text = (value: string): Inline => ({ kind: "text", value });
// 改行は、コードの書式の中でも段落や行を切るので、空白にする
const code = (value: string): Inline => ({ kind: "code", value: value.replaceAll(/[\r\n]/gu, " ") });
const paragraph = (...inlines: Inline[]): Block => ({ kind: "paragraph", inlines });
const heading = (value: string): Block => ({ kind: "heading", text: value });
// GitHub のコードの塊は、` が 3 つ以上で囲む
const minFence = 3;

function comparedInlines({ worktree, branch, base }: ChangesResponse) {
  if (worktree) {
    return branch === "" ? [text("作業中の変更")] : [code(branch), text(" の作業中の変更")];
  }
  return [code(branch), text(" → "), code(base)];
}

// NAV-06。結果が途中までのことを、受け取った人にも伝える。名前は、書いた人が画面で確かめる
function noticeBlocks(data: ChangesResponse) {
  const lacks: Array<[number, string, string]> = [
    [(data.unread ?? []).length, "解析に入っていない Go のファイル", "変更した関数"],
    [Object.values(unreadableGroups(data)).flat().length, "読めなかったパッケージ", "影響"],
    [(data.missing ?? []).length, "取得できなかった依存のパッケージ", "影響"],
  ];
  const texts = lacks.flatMap(([count, what, missed]) =>
    count > 0 ? [`${what}が ${count.toLocaleString()} 件あり、${missed}を見落としているかもしれません。`] : [],
  );
  if (data.uncommitted) {
    texts.unshift("まだコミットしていない変更は、結果に入っていません。");
  }
  return texts.map((lack) => paragraph(text(lack)));
}

// 文は「変更した関数」の欄（DIF-05）と同じ。移した先と元のファイル、前の名前も、コードの書式にする
function howInlines({ status, oldName, otherFile, line }: ChangedFunction) {
  if (otherFile !== undefined) {
    return [text("、"), code(otherFile), text(line === undefined ? " へ移した）" : " から移した）")];
  }
  if (oldName !== undefined) {
    return [text("、"), code(oldName), text(" から変更）")];
  }
  const how = { added: "追加", deleted: "削除" }[status];
  return [text(how === undefined ? "）" : `、${how}）`)];
}

// 移した関数は、前と後のファイルに 1 行ずつ出す。件数は「変更の確認」の数と同じにする
function functionBlocks({ functions, counts }: ChangesResponse): Block[] {
  const changed = (functions ?? []).flatMap(({ file, functions: inFile }) =>
    (inFile ?? [])
      .filter(({ test }) => !test)
      .map((fn) => [code(fn.name), text("（"), code(file)].concat(howInlines(fn))),
  );
  return [heading(`変更した関数 ${counts.changed.toLocaleString()} 件`), { kind: "list", items: changed }];
}

function entryInlines({ method, path, file, line, before }: ChangeEntry) {
  return [code(nameOfEntry({ method, path, file, line, before: false })), text(before ? "（変える前の登録）" : "")];
}

function entryBlocks({ entries }: ChangesResponse): Block[] {
  const reached = entries ?? [];
  const head = heading(`届く入口 ${reached.length.toLocaleString()} 件`);
  if (reached.length === 0) {
    return [head, paragraph(text("変更した関数から届く入口は、見つかりませんでした。"))];
  }
  return [head, { kind: "list", items: reached.map((entry) => entryInlines(entry)) }];
}

function callInlines({ before, calls }: ChangePlace) {
  return (calls ?? []).flatMap(({ file, line, name }, i) => [
    text(`${i === 0 ? " · " : "、"}${before ? "変える前は " : ""}`),
    code(`${file}:${line}`),
    text(" で "),
    code(name),
    text(before ? " を呼んでいた" : " を呼ぶ"),
  ]);
}

// 形は、一覧を写す文（DIF-10）にそろえる。画面で省いた呼んでいる行と入口も、すべて書く
function placeBlocks(data: ChangesResponse, { tested, entries: withEntries }: ReportOptions): Block[] {
  const places = data.places ?? [];
  const entries = data.entries ?? [];
  const blocks = [heading(`確認する場所 ${places.length.toLocaleString()} 件`)];
  if (data.deeper > 0) {
    blocks.push(paragraph(text(`${cutOf(data.depth)}。その先に ${data.deeper.toLocaleString()} 件`)));
  }
  if (places.length === 0) {
    return [...blocks, paragraph(text("変更した関数を呼んでいる関数はありません。"))];
  }
  const items = places.map((place) =>
    [code(place.name)].concat(
      callInlines(place),
      withEntries
        ? (place.entries ?? []).flatMap((i) => (entries[i] ? [text(" · 入口 ")].concat(entryInlines(entries[i])) : []))
        : [],
      text(` · ${place.depth.toLocaleString()} 段${tested ? ` · ${place.tested ? "テストあり" : "テストなし"}` : ""}`),
    ),
  );
  return [...blocks, { kind: "list", items }];
}

function filesInlines(files: Array<[string, number]>) {
  const { named, rest } = shownFilesOf(files);
  const inlines = named.flatMap(([file, count], i) => [
    text(i === 0 ? "" : "、"),
    code(file),
    text(`（${count.toLocaleString()} 件）`),
  ]);
  return inlines.concat(text(`${rest > 0 ? `、ほか ${rest.toLocaleString()} ファイル` : ""}が対象です。`));
}

function whereInlines({ worktree, current, branch }: ChangesResponse) {
  const here = "プロジェクトのフォルダで流します。";
  return worktree || current ? [text(here)] : [code(branch), text(` に切り替えてから、${here}`)];
}

function testBlocks(data: ChangesResponse, { tested }: ReportOptions): Block[] {
  const tests = data.tests ?? [];
  const files = filesOf(tests);
  const blocks: Block[] = [];
  if (tests.length === 0) {
    blocks.push(heading("流すテスト"), paragraph(text("変更を確かめるテストは、見つかりませんでした。")));
  } else {
    blocks.push(
      heading(`流すテスト ${files.length.toLocaleString()} ファイル · ${tests.length.toLocaleString()} 件`),
      // 書いた人の作業中のフォルダの場所は、読む人の手元では違うので書かない
      { kind: "command", value: data.testRun },
      // 変更の確認（DIF-12）と同じく、今いないブランチのテストは、切り替えてから流す
      paragraph(...whereInlines(data), ...filesInlines(files)),
    );
  }
  const { untested } = data.counts;
  if (tested && untested > 0) {
    const cut = data.deeper > 0 ? `（${cutOf(data.depth)}）` : "";
    blocks.push(
      paragraph(text(`テストがない ${untested.toLocaleString()} か所${cut}は、手で動かして確かめてください。`)),
    );
  }
  return blocks;
}

// 抜粋するのは、テスト以外の変更した関数があるファイル。関数の終わりの行は応答にないので、ファイルの差分をそのまま出す
export function excerptFilesOf({ functions }: ChangesResponse) {
  return (functions ?? [])
    .filter(({ functions: inFile }) => (inFile ?? []).some(({ test }) => !test))
    .map(({ file }) => file);
}

const signOf: Record<string, string> = { added: "+", deleted: "-" };

function excerptLine(line: DiffLine) {
  const body = textOf(line);
  const cut = line.cut !== undefined || body.length > excerptWidth;
  const shown = `${signOf[line.kind] ?? " "}${cut ? `${body.slice(0, excerptWidth)} …` : body}`;
  return line.noNewline ? [shown, String.raw`\ No newline at end of file`] : [shown];
}

// git と同じく、塊の初めに @@ の行を置く。行の数は、切る前の塊の数にする
function hunkLines({ hunks }: FileDiffResponse) {
  return (hunks ?? []).map(({ old, new: first, lines }) => {
    const all = lines ?? [];
    const olds = all.filter(({ kind }) => kind !== "added").length;
    const news = all.filter(({ kind }) => kind !== "deleted").length;
    return { head: `@@ -${old},${olds} +${first},${news} @@`, lines: all.flatMap((line) => excerptLine(line)) };
  });
}

function fileExcerptBlocks({ file, diff }: FileExcerpt): Block[] {
  const name = paragraph(code(file));
  if (diff === null) {
    return [name, paragraph(text("差分は、もうありません。"))];
  }
  const lines: string[] = [];
  let rest = diff.omitted;
  for (const hunk of hunkLines(diff)) {
    // @@ の行も、上限に数える
    const room = excerptLines - lines.length - 1;
    if (room > 0) {
      lines.push(hunk.head, ...hunk.lines.slice(0, room));
    }
    rest += Math.max(0, hunk.lines.length - Math.max(0, room));
  }
  if (lines.length === 0) {
    return [name, paragraph(text("変わった行はありません。"))];
  }
  const blocks: Block[] = [name, { kind: "diff", lines }];
  if (rest > 0) {
    blocks.push(paragraph(text(`残りの ${rest.toLocaleString()} 行は省きました。`)));
  }
  return blocks;
}

function excerptBlocks(data: ChangesResponse, excerpt: Loaded<FileExcerpt[]>): Block[] {
  const head = heading("コードの抜粋");
  if (excerpt.kind === "loading") {
    return [head, paragraph(text("コードの抜粋を読み込んでいます。"))];
  }
  if (excerpt.kind === "error") {
    return [head, paragraph(text("コードの抜粋を読み込めませんでした。抜粋を外せば、ほかを写せます。"))];
  }
  const rest = excerptFilesOf(data).length - excerpt.value.length;
  const blocks = [head, ...excerpt.value.flatMap((found) => fileExcerptBlocks(found))];
  if (rest > 0) {
    blocks.push(paragraph(text(`ほかの ${rest.toLocaleString()} ファイルは省きました。`)));
  }
  return blocks;
}

export function reportOf(data: ChangesResponse, options: ReportOptions = defaultOptions): Block[] {
  return [
    { kind: "title", text: "影響の確認（atlas-tool）" },
    paragraph(...comparedInlines(data)),
    ...noticeBlocks(data),
    ...functionBlocks(data),
    ...(options.excerpt ? excerptBlocks(data, options.excerpt) : []),
    ...(options.entries ? entryBlocks(data) : []),
    ...placeBlocks(data, options),
    ...testBlocks(data, options),
  ];
}

function longestRun(value: string) {
  return Math.max(0, ...[...value.matchAll(/`+/gu)].map(([run]) => run.length));
}

// GFM のコードの書式。中の ` より長い ` で囲む。端が ` か、両端が空白なら、読むときに 1 つずつ削られる空白を足す
function codeSpan(value: string) {
  const fence = "`".repeat(longestRun(value) + 1);
  const pads = value.startsWith("`") || value.endsWith("`") || /^ .*[^ ].* $/u.test(value);
  return pads ? `${fence} ${value} ${fence}` : `${fence}${value}${fence}`;
}

// 書いた文は記号を含まないが、変えたときに Markdown の記号にならないよう、ASCII の記号を外す
function escaped(value: string) {
  return value.replaceAll(/[\\`*_[\]<>#|~&!]/gu, "\\$&");
}

function inlineText(inlines: Inline[]) {
  return inlines.map(({ kind, value }) => (kind === "code" ? codeSpan(value) : escaped(value))).join("");
}

// 中の ` より長い ` で囲むので、コードに ``` があっても塊が切れない
function fenced(language: string, value: string) {
  const fence = "`".repeat(Math.max(minFence, longestRun(value) + 1));
  return `${fence}${language}\n${value}\n${fence}`;
}

function blockText(block: Block) {
  switch (block.kind) {
    case "title": {
      return `## ${escaped(block.text)}`;
    }
    case "heading": {
      return `### ${escaped(block.text)}`;
    }
    case "paragraph": {
      return inlineText(block.inlines);
    }
    case "list": {
      return block.items.map((item) => `- ${inlineText(item)}`).join("\n");
    }
    case "command": {
      return fenced("sh", block.value);
    }
    case "diff": {
      return fenced("diff", block.lines.join("\n"));
    }
  }
}

export function reportMarkdown(blocks: Block[]) {
  return `${blocks.map((block) => blockText(block)).join("\n\n")}\n`;
}
