import { useSyncExternalStore } from "react";

export type ScreenId =
  | "graph"
  | "diff"
  | "report"
  | "entry"
  | "hotspot"
  | "tour"
  | "rules"
  | "project-settings"
  | "projects"
  | "analyzing"
  | "analyze-error"
  | "project-add"
  | "settings";

export const screenTitles: Record<ScreenId, string> = {
  graph: "つながり",
  diff: "変更の確認",
  report: "PRに貼る報告",
  entry: "入口から見る",
  hotspot: "注意するファイル",
  tour: "読む順番",
  rules: "構造のルール",
  "project-settings": "プロジェクトの設定",
  projects: "プロジェクトの一覧",
  analyzing: "解析しています",
  "analyze-error": "解析できませんでした",
  "project-add": "プロジェクトを追加",
  settings: "全体の設定",
};

// サーバーにパスごとの画面を教えずに済み、知らないパスは今のまま 404 にできるため、画面は # で持つ
export function screenHref(id: ScreenId, params?: Record<string, string>) {
  return params === undefined ? `#/${id}` : `#/${id}?${new URLSearchParams(params).toString()}`;
}

function isScreenId(value: string): value is ScreenId {
  return Object.hasOwn(screenTitles, value);
}

// decodeURIComponent と違い、URLSearchParams は壊れた % でも例外を投げない
function splitHash() {
  const [path = "", ...query] = globalThis.location.hash.replace(/^#\//u, "").split("?");
  // URLSearchParams は先頭の ? を 1 つ取り除くので、付けて渡し、?? の後ろを ?depth という名前のまま読ませる
  return { path, params: new URLSearchParams(`?${query.join("?")}`) };
}

// PRJ-04。起動したときに開く、# の無い URL では、プロジェクトの一覧を出す
function readScreen(): ScreenId {
  const { path } = splitHash();
  if (path === "") {
    return "projects";
  }
  return isScreenId(path) ? path : "graph";
}

function subscribe(onChange: () => void) {
  globalThis.addEventListener("hashchange", onChange);
  return () => globalThis.removeEventListener("hashchange", onChange);
}

export function useScreen() {
  return useSyncExternalStore(subscribe, readScreen);
}

// 図の中心を決める条件。開いた列（open）は、その図の列なので、別の図には使わない
const mapParams = new Set(["unit", "file", "package"]);
// 関数の単位では、同じファイルの別の関数でも、別の図になる
const functionMapParams = new Set([...mapParams, "function", "line"]);
// 「変更の確認」の図は、比べるブランチか、作業中の変更かで決まる。file は、左に出す差分のファイルなので、図は変わらない
const changesMapParams = new Set(["branch", "base", "worktree"]);

function paramsOfMap(unit: string | null) {
  if (readScreen() === "diff" || readScreen() === "report") {
    return changesMapParams;
  }
  return unit === "function" ? functionMapParams : mapParams;
}

// 今と同じ条件で、別の画面を開く URL の # から後ろ。「変更の確認」と「PRに貼る報告」は、同じ比べたものと深さを見せる
// next の条件は、空なら除き、そうでなければ置き換える
function sameParamsHref(id: ScreenId, next: Record<string, string>) {
  const { params } = splitHash();
  for (const [name, value] of Object.entries(next)) {
    if (value === "") {
      params.delete(name);
    } else {
      params.set(name, value);
    }
  }
  return `#/${id}?${params.toString()}`;
}

// 左でファイルを選ぶような、URL の変化に合わせて描き直す
export function useSameParamsHref(id: ScreenId, next: Record<string, string> = {}) {
  return useSyncExternalStore(subscribe, () => sameParamsHref(id, next));
}

// 今の画面の条件のうち、next の名前のものだけを変えた URL の # から後ろ。空の値の条件は除く
export function screenParamsHref(next: Record<string, string>) {
  const { params } = splitHash();
  const inMap = paramsOfMap(next.unit ?? params.get("unit"));
  if (Object.entries(next).some(([name, value]) => inMap.has(name) && value !== (params.get(name) ?? ""))) {
    params.delete("open");
  }
  for (const [name, value] of Object.entries(next)) {
    if (value === "") {
      params.delete(name);
    } else {
      params.set(name, value);
    }
  }
  return `#/${readScreen()}?${params.toString()}`;
}

// screenParamsHref を、URL の変化に合わせて描き直す
export function useScreenParamsHref(next: Record<string, string>) {
  return useSyncExternalStore(subscribe, () => screenParamsHref(next));
}

// 選んだものを「つながり」で開く URL の # から後ろ。「つながり」にいれば、開いた列（open）のほかの、深さのような条件を保つ
export function graphHref(next: Record<string, string>) {
  if (readScreen() === "graph") {
    return screenParamsHref({ ...next, open: "" });
  }
  const project = splitHash().params.get("project") ?? "";
  return screenHref(
    "graph",
    Object.fromEntries(Object.entries({ project, ...next }).filter(([, value]) => value !== "")),
  );
}

// 今の画面の条件のうち、next の名前のものだけを変えて、1 つの履歴に積む
export function setScreenParams(next: Record<string, string>) {
  // pushState と違い、hash への代入は hashchange を出すので、購読している画面が描き直される
  globalThis.location.hash = screenParamsHref(next).slice(1);
}

// 開いたときに画面が決めた条件は、履歴に積まずに今の履歴を置き換える。積むと、「戻る」で決める前に戻り、また決め直されて戻れない
export function replaceScreenParams(next: Record<string, string>) {
  globalThis.location.replace(screenParamsHref(next));
}

// 値が壊れていれば initial を返す。URL と同じ値への書き換えは、履歴に積まないように無視する。壊れた値と空の値は、initial を選んでも書き換える
export function useScreenParam(name: string, initial: string, isValid: (value: string) => boolean) {
  const param = useSyncExternalStore(subscribe, () => splitHash().params.get(name));
  const value = param !== null && isValid(param) ? param : initial;

  function setValue(next: string) {
    if (param === "" || next !== (param ?? initial)) {
      setScreenParams({ [name]: next });
    }
  }

  return [value, setValue] as const;
}
