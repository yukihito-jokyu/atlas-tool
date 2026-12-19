import { useSyncExternalStore } from "react";

import { loadText, saveText } from "./browser-storage";

export type Pane = "tree" | "code";

export const minCodeWidth = 240;
const initialCodeWidth = 360;

// MAP-05。欄の見方は、プロジェクトに依らず、ブラウザに 1 つ覚える。
// 別のタブで変えたほかの値を消さないよう、値ごとにキーを分け、変えた値だけを書く
const widthKey = "atlas-tool:graph:code-width";
const closedMark = "closed";

function closedKey(pane: Pane) {
  return `atlas-tool:graph:closed:${pane}`;
}

function loadCodeWidth() {
  const text = loadText(widthKey);
  const width = Number(text);
  return /^\d+$/u.test(text) && Number.isSafeInteger(width) && width >= minCodeWidth ? width : initialCodeWidth;
}

// 開いた欄が一瞬見えないよう、初めに描く前に読む
let closedPanes: ReadonlySet<Pane> = new Set(
  (["tree", "code"] as const).filter((pane) => loadText(closedKey(pane)) === closedMark),
);
let codeWidth = loadCodeWidth();
const listeners = new Set<() => void>();

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => listeners.delete(onChange);
}

function notify() {
  for (const onChange of listeners) {
    onChange();
  }
}

export function setPaneClosed(pane: Pane, closed: boolean) {
  const next = new Set(closedPanes);
  if (closed) {
    next.add(pane);
  } else {
    next.delete(pane);
  }
  closedPanes = next;
  saveText(closedKey(pane), closed ? closedMark : "");
  notify();
}

export function usePaneClosed(pane: Pane) {
  return useSyncExternalStore(subscribe, () => closedPanes.has(pane));
}

export function setCodeWidth(width: number) {
  codeWidth = width;
  saveText(widthKey, String(width));
  notify();
}

// 人が決めた幅。窓が狭いときに見せる幅は、これより狭いことがある
export function useCodeWidth() {
  return useSyncExternalStore(subscribe, () => codeWidth);
}
