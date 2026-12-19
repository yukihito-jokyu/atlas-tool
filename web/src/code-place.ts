// NAV-03。「戻る」で読んでいた所に戻すため、欄の縦の送りを、今の履歴に覚える。
// URL に入れると、送るたびに URL が変わり、開く人にも関係のない値が残る
export function rememberPlace(top: number) {
  globalThis.history.replaceState({ codeTop: top }, "");
}

type Leaving = (href: string, file: string, line: number) => void;
const leavings = new Set<Leaving>();

// コードの欄の外から、file の line を見せる href へ移る前に呼び、欄に、読んでいた所を覚えさせる
export function leavePlace(href: string, file: string, line: number) {
  for (const leaving of leavings) {
    leaving(href, file, line);
  }
}

export function onLeavePlace(leaving: Leaving) {
  leavings.add(leaving);
  return () => {
    leavings.delete(leaving);
  };
}

// 覚えていない履歴なら null を返す
export function rememberedPlace() {
  const state: unknown = globalThis.history.state;
  if (typeof state === "object" && state !== null && "codeTop" in state && typeof state.codeTop === "number") {
    return state.codeTop;
  }
  return null;
}
