import { useScreenParam } from "./screens";

const views = new Set(["show", "hide"]);

// DIR-06
export function useTestView() {
  return useScreenParam("tests", "show", (param) => views.has(param));
}

// MAP-08。テストを隠すのと同じく、図に何を描くかの条件なので、URL の impact に入れる（NAV-03）
export function useImpactView() {
  return useScreenParam("impact", "show", (param) => views.has(param));
}

// MAP-06。列ごとに開いた数。形は map-fold.ts で読み書きする
export function useOpenColumns() {
  return useScreenParam("open", "", () => true);
}

// hint は、メニューに出す説明
export const depths = [
  { value: "1", label: "1 段だけ", hint: "直接呼んでいる関数だけ" },
  { value: "3", label: "3 段まで", hint: "3 段先までたどります" },
  { value: "all", label: "すべて", hint: "入口までたどります" },
];

// FUN-03。呼んでいる側をたどる深さ。値は、API の depth と同じ
export function useDepth() {
  return useScreenParam("depth", "3", (param) => depths.some(({ value }) => value === param));
}

// API が答えた段の上限の名前。0 は「すべて」で、どれにも当たらない
export function cutOf(limit: number) {
  return depths.find(({ value }) => value === String(limit))?.label;
}

// FUN-02。図と木。どちらも、同じ深さの、同じ答えを見せる
export function useFunctionView() {
  return useScreenParam("view", "map", (param) => param === "map" || param === "tree");
}

// DIF-09。一覧と図。どちらも、同じ答えを見せる
export function usePlacesView() {
  return useScreenParam("view", "list", (param) => param === "list" || param === "map");
}

// FUN-02。木の向き
export function useCallSide() {
  const [side, setSide] = useScreenParam("side", "callers", (param) => param === "callers" || param === "callees");
  return [side === "callees" ? side : "callers", setSide] as const;
}
