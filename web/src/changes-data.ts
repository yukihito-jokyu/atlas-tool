import { useEffect, useRef, useState } from "react";

import { fetchChanges, startChanges } from "./api";
import type { SelectedBranches } from "./api";
import type { ChangesResponse } from "./api-types";
import { useScreenParam } from "./screens";

// 「解析しています」と同じ間隔
const pollMs = 1000;

type Watch = { kind: "loading" } | { kind: "error" } | { kind: "missing" } | { kind: "read"; data: ChangesResponse };

const anyName = () => true;

// DIF-01、NAV-03。URL で選んだブランチ。選んでいなければ空
export function useSelectedBranches() {
  const [branch, setBranch] = useScreenParam("branch", "", anyName);
  const [base, setBase] = useScreenParam("base", "", anyName);
  return { selected: { branch, base }, setBranch, setBase };
}

type Started = { key: string; request: ReturnType<typeof startChanges> };

// 深さを変えている間は、前の答えを出したままにする。ブランチを変えたら、前のブランチの答えは出さない。
// 解析は、ブランチを選ぶたびに 1 回だけ頼む。聞き直すたびに頼むと、別のブランチを見るタブどうしが、互いの解析をやめ合う。
// again は、ボタンで読み直したこと。失敗は頼み直すまで残るので、読み直したブランチが失敗していても頼む
export function useChanges(project: string, { branch, base }: SelectedBranches, depth: string, again: boolean): Watch {
  const key = JSON.stringify([project, branch, base]);
  const [held, setHeld] = useState<{ key: string; watch: Watch }>();
  const started = useRef<Started>(undefined);
  const retried = useRef(again ? key : undefined);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const selected = { branch, base };

    // 頼んだものが届く前に読むと、まだ未解析と返る。前のブランチの分が後から届くと、新しいブランチの解析がやめられる
    async function settle() {
      const last = started.current;
      try {
        await last?.request;
      } catch (error) {
        if (last?.key === key) {
          throw error;
        }
      }
    }

    async function read() {
      await settle();
      const data = await fetchChanges(project, selected, depth);
      if (stopped || data === null || started.current?.key === key) {
        return data;
      }
      // ほかのタブが頼んだものも、頼んだこととする。止められたときに頼み直すと、止めたほうの解析をやめさせる
      if (data.state === "analyzing") {
        started.current = { key, request: Promise.resolve(data) };
      } else if (data.state === "notAnalyzed" || (retried.current === key && data.state === "failed")) {
        started.current = { key, request: startChanges(project, selected) };
        return await started.current.request;
      }
      return data;
    }

    async function poll() {
      try {
        const data = await read();
        if (stopped) {
          return;
        }
        setHeld({ key, watch: data === null ? { kind: "missing" } : { kind: "read", data } });
        if (data?.state === "analyzing") {
          timer = setTimeout(() => void poll(), pollMs);
        }
      } catch {
        if (!stopped) {
          setHeld({ key, watch: { kind: "error" } });
        }
      }
    }
    void poll();

    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [key, project, branch, base, depth]);

  return held?.key === key ? held.watch : { kind: "loading" };
}
