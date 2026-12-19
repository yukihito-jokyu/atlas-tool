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
