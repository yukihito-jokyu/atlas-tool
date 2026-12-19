// MAP-14。前に選んでいたファイルは、図の見方なので解析の結果とは別にし、ブラウザにプロジェクトごとに覚える
function keyOf(project: string) {
  return `atlas-tool:graph:file:${project}`;
}

// 保存を使えないブラウザでは覚えず、開くたびに最も使われているファイルを選ぶ
export function rememberFile(project: string, file: string) {
  try {
    localStorage.setItem(keyOf(project), file);
  } catch {
    // 覚えられなくても、図は出せる
  }
}

export function rememberedFile(project: string) {
  try {
    return localStorage.getItem(keyOf(project)) ?? "";
  } catch {
    return "";
  }
}
