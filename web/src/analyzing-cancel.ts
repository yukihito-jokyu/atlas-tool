import { useCallback, useRef, useState } from "react";

import { cancelAnalysis } from "./analysis-api";
import { screenHref } from "./screens";
import type { ScreenId } from "./screens";

// やめた後は、前回の結果があれば「つながり」へ、なければ一覧へ移る
const canceledTo: Record<string, ScreenId> = { analyzed: "graph", failed: "analyze-error", notAnalyzed: "projects" };

export function leave(next: ScreenId, params?: Record<string, string>) {
  // 履歴に積むと、「戻る」で「解析しています」に戻り、また移されて、前の画面へ戻れない
  globalThis.location.replace(screenHref(next, next === "projects" ? undefined : params));
}

// ANA-20。paused の間は、読んだ解析の様子で動かない。やめた後は未解析と答えるので、読んで動くと解析を始め直す
export type Canceling = "idle" | "canceling" | "failed";

export function useCancel(project: string) {
  const paused = useRef(false);
  const [canceling, setCanceling] = useState<Canceling>("idle");

  const cancel = useCallback(async () => {
    if (paused.current) {
      return;
    }
    paused.current = true;
    setCanceling("canceling");
    try {
      const analysis = await cancelAnalysis(project);
      // 登録していないプロジェクトは、一覧へ戻す
      const next = analysis === null ? "projects" : canceledTo[analysis.state];
      if (next !== undefined) {
        leave(next, { project });
        return;
      }
      setCanceling("idle");
    } catch {
      setCanceling("failed");
    }
    paused.current = false;
  }, [project]);

  return { paused, canceling, cancel };
}
