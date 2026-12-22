import { useSyncExternalStore } from "react";

import { loadText, saveText } from "./browser-storage";

export type Theme = "system" | "light" | "dark";

// SET-02。全体の設定はプロジェクトに依らず、開く前に色を決めたいので、ブラウザに 1 つ覚える
const themeKey = "atlas-tool:theme";
const listeners = new Set<() => void>();

function readTheme(): Theme {
  const saved = loadText(themeKey);
  return saved === "light" || saved === "dark" ? saved : "system";
}

// seiten.css の色は light-dark() なので、color-scheme を明か暗に決めれば、すべての画面の色が替わる
export function applyTheme() {
  const theme = readTheme();
  document.documentElement.style.colorScheme = theme === "system" ? "" : theme;
}

export function chooseTheme(theme: Theme) {
  saveText(themeKey, theme);
  applyTheme();
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => listeners.delete(onChange);
}

export function useTheme() {
  return useSyncExternalStore(subscribe, readTheme);
}

// 別のタブで選び直したときも、開いているタブの色を合わせる
export function followOtherTabs() {
  globalThis.addEventListener("storage", (event) => {
    if (event.key === themeKey) {
      chooseTheme(readTheme());
    }
  });
}
