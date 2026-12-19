import { useState } from "react";

export type Branches = { closed: Set<string>; active: string };

const allOpen: Branches = { closed: new Set(), active: "" };

// 閉じた枝と、キーボードで選んでいる行。図に切り替えても残るよう、木の外で持つ。別の関数のものは使わない
export function useBranches(selected: string | undefined) {
  const [state, setState] = useState({ of: selected, branches: allOpen });
  const branches = state.of === selected ? state.branches : allOpen;
  return { branches, setBranches: (next: Branches) => setState({ of: selected, branches: next }) };
}
