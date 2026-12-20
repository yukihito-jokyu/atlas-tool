import { useEffect, useRef, useState } from "react";

import { fetchChanges, startChanges } from "./api";
import type { ChangesResponse } from "./api-types";

// 「解析しています」と同じ間隔
const pollMs = 1000;

type Watch = { kind: "loading" } | { kind: "error" } | { kind: "missing" } | { kind: "read"; data: ChangesResponse };

// 深さを変えている間は、前の答えを出したままにする。
// 解析は、開いてから 1 回だけ頼む。聞き直すたびに頼むと、別のブランチを見るタブどうしが、互いの解析をやめ合う。
// again は、ボタンで読み直したこと。失敗は頼み直すまで残るので、このときは失敗していても頼む
export function useChanges(project: string, depth: string, again: boolean): Watch {
  const [watch, setWatch] = useState<Watch>({ kind: "loading" });
  const started = useRef<ReturnType<typeof startChanges>>(undefined);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    async function read() {
      // 頼んだものが届く前に読むと、まだ未解析と返る
      await started.current;
      const data = await fetchChanges(project, depth);
      const startable = data?.state === "notAnalyzed" || (again && data?.state === "failed");
      if (stopped || !startable || started.current !== undefined) {
        return data;
      }
      started.current = startChanges(project);
      return await started.current;
    }

    async function poll() {
      try {
        const data = await read();
        if (stopped) {
          return;
        }
        setWatch(data === null ? { kind: "missing" } : { kind: "read", data });
        if (data?.state === "analyzing") {
          timer = setTimeout(() => void poll(), pollMs);
        }
      } catch {
        if (!stopped) {
          setWatch({ kind: "error" });
        }
      }
    }
    void poll();

    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [project, depth, again]);

  return watch;
}
