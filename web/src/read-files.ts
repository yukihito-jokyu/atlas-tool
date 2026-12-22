// TUR-04。プロジェクトごとの読んだファイル。端末への保存は #105 で作るので、ページを開き直すまで持つ
export const readFiles = new Map<string, ReadonlySet<string>>();

// 外したプロジェクトの ID は、同じ名前の別のリポジトリを足すと使い直されるので、印を残さない（6.2）
export function forgetReadFiles(project: string) {
  readFiles.delete(project);
}
