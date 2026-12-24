// RUL-05。「もう一度確かめる」で、atlas.yml を読み直して確かめる
import { useState } from "react";

import { fetchRules } from "./api";
import { useRenewed } from "./loaded";

// refocus は、確かめ直した後に出るボタンへ、預けたフォーカスを戻すためのもの
export type Recheck = { run: () => void; refocus: boolean };

// プロジェクトを切り替えると、部品ごと作り直すので、project は変わらない
function loadOf(project: string) {
  return async () => await fetchRules(project);
}

// 押すたびに新しい load に替え、前の結果を出したまま読み直させる
export function useRecheck(project: string) {
  const [load, setLoad] = useState(() => loadOf(project));
  const [rechecked, setRechecked] = useState(false);
  const recheck: Recheck = {
    run: () => {
      setLoad(() => loadOf(project));
      setRechecked(true);
    },
    refocus: rechecked,
  };
  return { state: useRenewed(load), recheck };
}
