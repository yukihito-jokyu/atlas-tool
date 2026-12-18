import { useSyncExternalStore } from "react";

export type ScreenId =
  | "graph"
  | "diff"
  | "entry"
  | "hotspot"
  | "tour"
  | "rules"
  | "project-settings"
  | "projects"
  | "project-menu"
  | "search"
  | "analyzing"
  | "settings";

export const screenTitles: Record<ScreenId, string> = {
  graph: "つながり",
  diff: "変更の確認",
  entry: "入口から見る",
  hotspot: "注意するファイル",
  tour: "読む順番",
  rules: "構造のルール",
  "project-settings": "プロジェクトの設定",
  projects: "プロジェクトの一覧",
  "project-menu": "プロジェクトを選ぶメニュー",
  search: "検索の候補",
  analyzing: "解析しています",
  settings: "全体の設定",
};

// サーバーにパスごとの画面を教えずに済み、知らないパスは今のまま 404 にできるため、画面は # で持つ
export function screenHref(id: ScreenId) {
  return `#/${id}`;
}

function isScreenId(value: string): value is ScreenId {
  return Object.hasOwn(screenTitles, value);
}

function readScreen(): ScreenId {
  const id = globalThis.location.hash.replace(/^#\//u, "");
  return isScreenId(id) ? id : "graph";
}

function subscribe(onChange: () => void) {
  globalThis.addEventListener("hashchange", onChange);
  return () => globalThis.removeEventListener("hashchange", onChange);
}

export function useScreen() {
  return useSyncExternalStore(subscribe, readScreen);
}
