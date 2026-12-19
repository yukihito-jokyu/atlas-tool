import { useCallback, useLayoutEffect, useRef } from "react";

function reveal(target: HTMLElement) {
  const { top, bottom } = target.getBoundingClientRect();
  const view = document.documentElement;
  // 画面の下に留めた倍率の部品の分。図がなければ auto なので、0 にする
  const covered = Number(getComputedStyle(view).scrollPaddingBottom.replace("px", "")) || 0;
  if (top < 0 || bottom > view.clientHeight - covered) {
    // 前後の箱も見えるよう、端でなく真ん中に置く
    target.scrollIntoView({ block: target.matches(".map-box") ? "center" : "start", inline: "nearest" });
  }
}

// MAP-09、FUN-02。図の箱か木の行を押して選び直すと、押した箱が消えたり、開いた長い列がたたまれたりする。
// 描き直した後に、選んだ箱を画面の中に見せ、フォーカスを移す。shown は、図に出している選んだもの
export function useFollowSelected(shown: string | undefined) {
  const view = useRef<HTMLDivElement>(null);
  const pressed = useRef(false);

  useLayoutEffect(() => {
    if (!pressed.current || shown === undefined) {
      return;
    }
    pressed.current = false;
    // 答えを待つ間にほかへ移っていたら、フォーカスを奪わない
    const active = document.activeElement;
    if (active !== document.body && !view.current?.contains(active)) {
      return;
    }
    const target = view.current?.querySelector<HTMLElement>(
      '.map-box[aria-pressed="true"], .map-list, .call-tree .tree',
    );
    if (target) {
      target.focus({ preventScroll: true });
      reveal(target);
    }
  }, [shown]);

  const follow = useCallback(() => {
    pressed.current = true;
  }, []);
  return { view, follow };
}
