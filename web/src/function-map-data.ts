// 関数の図と、コードの下に出す数を、同じ 1 つの答えから作る（FUN-06）
import { createContext, use, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { fetchFunctionMap } from "./api";
import type { FunctionChoice } from "./api";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { useDepth } from "./map-views";
import { rememberedFunction, rememberFunction } from "./remembered-function";
import { replaceScreenParams, useScreenParam } from "./screens";

type Answer = Awaited<ReturnType<typeof fetchFunctionMap>>;
type FunctionMapState = { state: Loaded<Answer>; reload: () => void };

const loading = { kind: "loading" } as const;

function noProvider() {
  throw new Error("FunctionMapProvider is missing");
}

const FunctionMapContext = createContext<FunctionMapState>({ state: loading, reload: noProvider });
export const FunctionMapProvider = FunctionMapContext.Provider;

export function useFunctionMap() {
  return use(FunctionMapContext);
}

function chosenIn(answer: Answer): FunctionChoice | undefined {
  const selected = typeof answer === "string" ? undefined : answer.functions?.[0];
  return selected && { file: selected.file, function: selected.fullName, line: String(selected.line) };
}

function isSame(x: FunctionChoice | undefined, y: FunctionChoice) {
  return x?.file === y.file && x.function === y.function && x.line === y.line;
}

// MAP-14。URL に関数がなければ、前に選んでいた関数を、解析し直して無くなっていれば最も多く呼ばれている関数を選ぶ。
// URL のファイルと別のファイルの関数は、前に選んでいても使わない
async function fetchChosen(project: string, choice: FunctionChoice, depth: string) {
  const remembered = choice.function === "" ? rememberedFunction(project) : undefined;
  if (remembered && (choice.file === "" || choice.file === remembered.file)) {
    const answer = await fetchFunctionMap(project, remembered, depth);
    if (typeof answer === "string" || chosenIn(answer) !== undefined) {
      return answer;
    }
  }
  return await fetchFunctionMap(project, choice, depth);
}

// URL の関数の前後を読む。選んだものが URL と違えば URL に入れ、入れ終わるまで読み込み中にする
export function useFunctionMapState(enabled: boolean): FunctionMapState {
  const [project] = useScreenParam("project", "", () => true);
  const [file] = useScreenParam("file", "", () => true);
  const [fn] = useScreenParam("function", "", () => true);
  const [line] = useScreenParam("line", "", () => true);
  const [depth] = useDepth();
  const [attempt, setAttempt] = useState(0);
  // URL を書き換えると読み直しになる。大きいリポジトリで 2 回待たせないよう、読んだ答えを 1 度だけ使う
  const answered = useRef<{ answer: Answer; attempt: number; depth: string } | undefined>(undefined);

  const load = useCallback(async () => {
    if (!enabled) {
      return "missing";
    }
    const choice = { file, function: fn, line };
    const before = answered.current;
    answered.current = undefined;
    if (before?.attempt === attempt && before.depth === depth && isSame(chosenIn(before.answer), choice)) {
      return before.answer;
    }
    return await fetchChosen(project, choice, depth);
  }, [enabled, project, file, fn, line, depth, attempt]);
  const state = useLoaded(load);
  const answer = enabled && state.kind === "done" ? state.value : undefined;
  const chosen = useMemo(() => answer && chosenIn(answer), [answer]);
  const settled = chosen === undefined || isSame(chosen, { file, function: fn, line });

  useEffect(() => {
    if (answer === undefined || chosen === undefined) {
      return;
    }
    if (settled) {
      rememberFunction(project, chosen);
    } else {
      answered.current = { answer, attempt, depth };
      replaceScreenParams(chosen);
    }
  }, [project, answer, chosen, settled, attempt, depth]);

  const reload = useCallback(() => setAttempt((count) => count + 1), []);
  return { state: settled ? state : loading, reload };
}
