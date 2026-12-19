import type { FunctionChoice } from "./api";
import { loadText, saveText } from "./browser-storage";

// MAP-14。前に選んでいた関数は、ファイルと同じく、ブラウザにプロジェクトごとに覚える
function keyOf(project: string) {
  return `atlas-tool:graph:function:${project}`;
}

export function rememberFunction(project: string, { file, function: fn, line }: FunctionChoice) {
  saveText(keyOf(project), new URLSearchParams({ file, function: fn, line }).toString());
}

export function rememberedFunction(project: string): FunctionChoice | undefined {
  const saved = new URLSearchParams(loadText(keyOf(project)));
  const [file, fn, line] = [saved.get("file") ?? "", saved.get("function") ?? "", saved.get("line") ?? ""];
  return file === "" || fn === "" ? undefined : { file, function: fn, line };
}
