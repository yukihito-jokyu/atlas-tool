import { loadText, saveText } from "./browser-storage";

// MAP-14。前に選んでいたファイルは、図の見方なので解析の結果とは別にし、ブラウザにプロジェクトごとに覚える
function keyOf(project: string) {
  return `atlas-tool:graph:file:${project}`;
}

export function rememberFile(project: string, file: string) {
  saveText(keyOf(project), file);
}

// 保存を使えないブラウザでは空を返し、開くたびに最も使われているファイルを選ばせる
export function rememberedFile(project: string) {
  return loadText(keyOf(project));
}
