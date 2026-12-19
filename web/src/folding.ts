// MAP-06。「ほか N」と「たたむ」を押すと、押した箱は消えることがあるので、フォーカスと見ている所を移す
import { useCallback, useLayoutEffect, useRef, useState } from "react";

import { setOpened } from "./map-fold";
import type { More } from "./map-fold";
import { moveMap } from "./pan";

type Target = { next: string[]; foldKey: string; x: number; y: number };

function targetOf(area: Element, { next, foldKey }: Target) {
  const opened = next.flatMap((id) => [...area.querySelectorAll<HTMLElement>(`[data-path="${CSS.escape(id)}"]`)]);
  const folds = [...area.querySelectorAll<HTMLElement>(`[data-fold="${foldKey}"]`)];
  // ディレクトリの単位のテストの箱は押せないので、フォーカスを受けない
  const focus = [...opened, ...folds].find((element) => element instanceof HTMLButtonElement);
  return { place: opened[0] ?? folds[0], focus };
}

// 開いたら、開いた初めの箱を、押した「ほか N」の所に出してフォーカスする。たたんだら、「ほか N」を、押した「たたむ」の所に出す。
// 答えは URL を通って後から描かれるので、押したときの所を覚えておき、描き直したときに合わせる
export function useFolding(open: string, drawn: unknown) {
  const area = useRef<HTMLDivElement>(null);
  const pending = useRef<Target>(null);
  const [status, setStatus] = useState("");

  useLayoutEffect(() => {
    const target = pending.current;
    if (target === null || area.current === null) {
      return;
    }
    pending.current = null;
    const { place, focus } = targetOf(area.current, target);
    focus?.focus({ preventScroll: true });
    if (place !== undefined) {
      const { x, y } = place.getBoundingClientRect();
      moveMap(area.current, { x: x - target.x, y: y - target.y });
    }
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [drawn]);

  const press = useCallback(
    (foldKey: string, more: More | undefined, button: Element) => {
      const { x, y } = button.getBoundingClientRect();
      pending.current = { next: more?.next ?? [], foldKey, x, y };
      setStatus(
        more === undefined ? "たたみました" : `${more.next.length} 開きました。残り ${more.hidden - more.next.length}`,
      );
      setOpened(open, foldKey, more?.extra ?? 0);
    },
    [open],
  );
  return { area, status, press };
}

export type Press = ReturnType<typeof useFolding>["press"];
