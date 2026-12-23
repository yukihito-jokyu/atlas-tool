// 解析しないフォルダの欄の、カンマで区切った値を、フォルダごとに分ける
export function splitFolders(value: string) {
  return value
    .split(",")
    .map((folder) => folder.trim())
    .filter((folder) => folder !== "");
}
