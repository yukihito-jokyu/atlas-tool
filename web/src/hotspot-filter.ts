// HOT-05。フォルダとテストの有無の絞り込みは画面で行い、注意度と順は絞り込む前の値を出す
import { useCallback, useMemo } from "react";

import type { HotspotItem } from "./api-types";
import { periods, useProjectDefaults } from "./project-defaults";
import { useScreenParam } from "./screens";

export { periods } from "./project-defaults";

// すべては空の値にして、URL から外す
export const testChoices = [
  { value: "", label: "すべて" },
  { value: "tested", label: "あり" },
  { value: "untested", label: "なし" },
] as const;

// 行のファイルがあるフォルダと、その親のフォルダ。選んだフォルダの下のフォルダのファイルも出すので、親も選べるようにする
function foldersOf(hotspots: HotspotItem[]) {
  const folders = new Set<string>();
  for (const { path } of hotspots) {
    const parts = path.split("/").slice(0, -1);
    for (let i = 1; i <= parts.length; i++) {
      folders.add(parts.slice(0, i).join("/"));
    }
  }
  return [...folders].toSorted();
}

export function useHotspotFilter(hotspots: HotspotItem[]) {
  const folders = useMemo(() => foldersOf(hotspots), [hotspots]);
  const [folderParam, setFolder] = useScreenParam("folder", "", () => true);
  const [tests, setTests] = useScreenParam("tests", "", (value) =>
    testChoices.some((choice) => choice.value === value),
  );
  // 解析の結果にないフォルダは、すべてとして扱う
  const folder = folders.includes(folderParam) ? folderParam : "";
  const matches = useCallback(
    ({ path, tested }: HotspotItem) =>
      (folder === "" || path.startsWith(`${folder}/`)) && (tests === "" || tested === (tests === "tested")),
    [folder, tests],
  );
  return { folders, folder, setFolder, tests, setTests, matches };
}

export type HotspotFilter = ReturnType<typeof useHotspotFilter>;

// NAV-06。フォルダは行のファイルから作るので、0 件になるのはテストの有無で絞ったときだけである
export function emptyFilterText({ folder, tests }: HotspotFilter) {
  const where = folder === "" ? "" : `${folder} の下に、`;
  return `${where}テストが${tests === "tested" ? "ある" : "ない"}ファイルはありません。フォルダかテストの条件を変えてください。`;
}

// HOT-03。URL に期間がないときは、プロジェクトの設定の初めの値にする
export function usePeriod() {
  const { period } = useProjectDefaults();
  return useScreenParam("period", period, (value) => periods.some((choice) => choice.value === value));
}
