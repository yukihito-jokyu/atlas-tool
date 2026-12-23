// DIF-12。流すテストのファイルの文
import type { ChangeTest } from "./api-types";

// 文が長くなりすぎないよう、ファイルは初めの 5 つだけを書く
const shownFiles = 5;

export function filesOf(tests: ChangeTest[]) {
  const counts = new Map<string, number>();
  for (const { file } of tests) {
    counts.set(file, (counts.get(file) ?? 0) + 1);
  }
  return [...counts];
}

export function shownFilesOf(files: Array<[string, number]>) {
  const named = files.slice(0, shownFiles);
  return { named, rest: files.length - named.length };
}

export function filesText(files: Array<[string, number]>) {
  const { named, rest } = shownFilesOf(files);
  const texts = named.map(([file, count]) => `${file}（${count.toLocaleString()} 件）`);
  return `${texts.join("、")}${rest > 0 ? `、ほか ${rest.toLocaleString()} ファイル` : ""}が対象です。`;
}
