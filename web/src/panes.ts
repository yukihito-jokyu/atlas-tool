import { useSyncExternalStore } from "react";

export type Pane = "tree" | "code";

// 閉じた欄。端末に保存する（MAP-05、#76）までは、画面を読み直すと開いた状態に戻る
let closedPanes: ReadonlySet<Pane> = new Set();
const listeners = new Set<() => void>();

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => listeners.delete(onChange);
}

export function setPaneClosed(pane: Pane, closed: boolean) {
  const next = new Set(closedPanes);
  if (closed) {
    next.add(pane);
  } else {
    next.delete(pane);
  }
  closedPanes = next;
  for (const onChange of listeners) {
    onChange();
  }
}

export function usePaneClosed(pane: Pane) {
  return useSyncExternalStore(subscribe, () => closedPanes.has(pane));
}
