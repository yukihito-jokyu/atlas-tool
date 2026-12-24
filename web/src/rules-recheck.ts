// RUL-05。「もう一度確かめる」で、atlas.yml を読み直して確かめる
import { useRef, useState } from "react";
import type { RefObject } from "react";

import { fetchRules } from "./api";
import { useRenewed } from "./loaded";

// holder は、確かめる間はボタンが消えるので、押したときにフォーカスを預ける要素。答えが何でも画面に残す。
// refocus は、確かめ直した後に出るボタンへ、預けたフォーカスを戻すためのもの
export type Recheck = { run: () => void; refocus: boolean; holder: RefObject<HTMLDivElement | null> };

// プロジェクトを切り替えると、部品ごと作り直すので、project は変わらない
function loadOf(project: string) {
  return async () => await fetchRules(project);
}

// StateView の決まりと同じく、これより短く枠を出すとちらつくので、確かめ直すときは、答えが早く来ても枠をこれだけ出す
const checkingAtLeastMs = 300;

function recheckOf(project: string) {
  return async () => {
    const shown = new Promise((resolve) => {
      setTimeout(resolve, checkingAtLeastMs);
    });
    // 確かめ直せなかったときも、枠を出したまま待つ
    try {
      return await fetchRules(project);
    } finally {
      await shown;
    }
  };
}

// 押すたびに新しい load に替え、前の結果を出したまま読み直させる
export function useRecheck(project: string) {
  const [load, setLoad] = useState(() => loadOf(project));
  const [rechecked, setRechecked] = useState(false);
  const holder = useRef<HTMLDivElement>(null);
  const recheck: Recheck = {
    run: () => {
      // 預け先は画面ほどの大きさがあり、入れようとしてページを送ると、押したボタンが動く
      holder.current?.focus({ preventScroll: true });
      setLoad(() => recheckOf(project));
      setRechecked(true);
    },
    refocus: rechecked,
    holder,
  };
  return { state: useRenewed(load), recheck };
}
