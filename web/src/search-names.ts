// SCH-01、SCH-03。検索欄の文字に当たる関数とファイルを、種類ごとに選ぶ
import type { NamedFile, NamedFunction, NamesResponse } from "./api-types";

// 種類ごとに出す数
const shownCount = 5;

export type Candidate = {
  id: string;
  name: string;
  // 同じ名前を見分ける場所
  place: string;
  test: boolean;
  // コードの行であること
  isCode: boolean;
  // 選ぶと「つながり」の URL に入れる条件
  params: Record<string, string>;
};

// names は、文字と比べる名前。paths は、文字に / があるときに比べるもの
type Target = { candidate: Candidate; names: string[]; paths: string[] };
type Kind = { label: string; targets: Target[] };
export type Kinds = Kind[];
export type Group = { label: string; count: number; candidates: Candidate[] };

// normalize は、濁点を別の文字で持つ macOS のファイルの名前を、打った文字とそろえる。
// 小文字では、Σ が語の終わりだけ別の形になって当たらないので、大文字で比べる
function fold(text: string) {
  return text.normalize().toUpperCase();
}

function compare<T extends number | string>(a: T, b: T) {
  if (a === b) {
    return 0;
  }
  return a < b ? -1 : 1;
}

// テストは後ろにまとめ、名前、場所の順にする。解析の結果の並びに頼らず、いつも同じ順にする
function functionTargets(functions: NamedFunction[]): Target[] {
  return functions
    .toSorted(
      (a, b) =>
        Number(a.test) - Number(b.test) ||
        compare(a.name, b.name) ||
        compare(a.file, b.file) ||
        compare(a.line, b.line) ||
        compare(a.fullName, b.fullName),
    )
    .map(({ fullName, name, file, line, test }) => ({
      candidate: {
        id: `${file}:${line} ${fullName}`,
        name,
        place: `${file}:${line}`,
        test,
        isCode: false,
        params: { unit: "function", file, function: fullName, line: String(line) },
      },
      // メソッドは、型の名前を付けても付けなくても、同じ名前として先に出す
      names: [fold(name), fold(name.slice(name.indexOf(".") + 1))],
      paths: [],
    }));
}

function fileTargets(files: NamedFile[]): Target[] {
  return files
    .map(({ path, test }) => ({ path, test, name: path.slice(path.lastIndexOf("/") + 1) }))
    .toSorted((a, b) => Number(a.test) - Number(b.test) || compare(a.name, b.name) || compare(a.path, b.path))
    .map(({ path, test, name }) => ({
      candidate: {
        id: path,
        name,
        place: path,
        test,
        isCode: false,
        params: { unit: "file", file: path, function: "", line: "" },
      },
      names: [fold(name)],
      paths: [fold(path)],
    }));
}

export function kindsOf({ files, functions }: NamesResponse): Kinds {
  return [
    { label: "関数", targets: functionTargets(functions ?? []) },
    { label: "ファイル", targets: fileTargets(files ?? []) },
  ];
}

// 同じ名前、初めが同じ名前、途中に含む名前の順に並べる
const matches = [
  (name: string, text: string) => name === text,
  (name: string, text: string) => name.startsWith(text),
  (name: string, text: string) => name.includes(text),
];

function groupOf({ label, targets }: Kind, text: string): Group {
  const ranked = matches.map((): Candidate[] => []);
  for (const { candidate, names, paths } of targets) {
    const compared = text.includes("/") ? paths : names;
    const rank = matches.findIndex((match) => compared.some((name) => match(name, text)));
    ranked[rank]?.push(candidate);
  }
  const found = ranked.flat();
  return { label, count: found.length, candidates: found.slice(0, shownCount) };
}

// 当たるもののない種類は入れない。query が空白だけなら、空にする
export function search(kinds: Kinds, query: string): Group[] {
  const text = fold(query.trim());
  return text === "" ? [] : kinds.map((kind) => groupOf(kind, text)).filter(({ count }) => count > 0);
}
