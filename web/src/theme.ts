import { useSyncExternalStore } from "react";

import { loadText, saveText } from "./browser-storage";

export type Theme = "system" | "light" | "dark";

// SET-02。全体の設定はプロジェクトに依らず、開く前に色を決めたいので、ブラウザに 1 つ覚える
const themeKey = "atlas-tool:theme";
const listeners = new Set<() => void>();

function loadTheme(): Theme {
  const saved = loadText(themeKey);
  return saved === "light" || saved === "dark" ? saved : "system";
}

// 覚えられないブラウザでも、開いている間は選んだ値を効かせる
let current = loadTheme();

function readTheme() {
  return current;
}

// seiten.css の色は light-dark() なので、color-scheme を明か暗に決めれば、すべての画面の色が替わる
export function applyTheme() {
  const theme = readTheme();
  document.documentElement.style.colorScheme = theme === "system" ? "" : theme;
}

function showTheme(theme: Theme) {
  current = theme;
  applyTheme();
  for (const listener of listeners) {
    listener();
  }
}

export function chooseTheme(theme: Theme) {
  saveText(themeKey, theme);
  showTheme(theme);
}

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => listeners.delete(onChange);
}

export function useTheme() {
  return useSyncExternalStore(subscribe, readTheme);
}

// 別のタブで選び直したときも、開いているタブの色を合わせる。保存領域を消したときは key が null になる
export function followOtherTabs() {
  globalThis.addEventListener("storage", (event) => {
    if (event.key === themeKey || event.key === null) {
      showTheme(loadTheme());
    }
  });
}
