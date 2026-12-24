// 構造のルールの画面が読む、ルールを確かめた結果
import { useCallback } from "react";

import { fetchRules } from "./api";
import { useLoaded } from "./loaded";

export function useRules(project: string) {
  const load = useCallback(async () => await fetchRules(project), [project]);
  return useLoaded(load);
}
