import { useCallback, useEffect, useMemo, useRef } from "react";

import { fetchSaved } from "./api";
import type { EntryResponse } from "./api-types";
import type { EntryChoice } from "./entry-model";
import { choiceOf, entryParams } from "./entry-model";
import { useLoaded } from "./loaded";
import { replaceScreenParams, useScreenParam } from "./screens";

// ENT-01〜ENT-07
async function fetchEntry(project: string, choice: EntryChoice) {
  const query = choice.file === "" ? "" : `?${new URLSearchParams(choice).toString()}`;
  return await fetchSaved<EntryResponse>(`/api/projects/${encodeURIComponent(project)}/entry${query}`);
}

type Answer = Awaited<ReturnType<typeof fetchEntry>>;

function isSame(x: EntryChoice, y: EntryChoice) {
  return x.method === y.method && x.path === y.path && x.file === y.file && x.line === y.line;
}

// URL の入口を読む。入口を選んでいなければ、API が選んだ入口を、履歴に積まずに URL に入れる
export function useEntry(project: string) {
  const [at] = useScreenParam("at", "", () => true);
  const [method] = useScreenParam("method", "", () => true);
  const [path] = useScreenParam("path", "", () => true);
  const choice = useMemo(() => choiceOf(at, method, path), [at, method, path]);
  // URL を書き換えると読み直しになる。大きいリポジトリで 2 回待たせないよう、読んだ答えを 1 度だけ使う
  const answered = useRef<{ choice: EntryChoice; answer: Answer } | undefined>(undefined);

  const load = useCallback(async () => {
    const before = answered.current;
    answered.current = undefined;
    if (before !== undefined && isSame(before.choice, choice)) {
      return before.answer;
    }
    return await fetchEntry(project, choice);
  }, [project, choice]);
  const state = useLoaded(load);
  const answer = state.kind === "done" && typeof state.value !== "string" ? state.value : undefined;
  const chosen = answer?.entries?.[answer.selected];
  const settled = choice.file !== "" || chosen === undefined;

  useEffect(() => {
    if (answer !== undefined && chosen !== undefined && !settled) {
      const params = entryParams(chosen);
      answered.current = { choice: choiceOf(params.at, params.method, params.path), answer };
      replaceScreenParams(params);
    }
  }, [answer, chosen, settled]);

  return settled ? state : { kind: "loading" as const };
}
