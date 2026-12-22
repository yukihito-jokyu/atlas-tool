import { useEffect, useRef, useState } from "react";

import { fetchChanges, startChanges } from "./api";
import type { ComparedCommits, SelectedBranches } from "./api";
import type { ChangesResponse } from "./api-types";
import { setScreenParams, useScreenParam } from "./screens";

// 「解析しています」と同じ間隔
const pollMs = 1000;

// justStarted は、data が、今頼んだ解析への答えであること
type Watch =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "missing" }
  | { kind: "read"; data: ChangesResponse; justStarted: boolean };

const anyName = () => true;

// DIF-01、DIF-02、NAV-03。URL で選んだブランチ。選んでいなければ空
// 作業中の変更は、どんな名前のブランチとも取り違えないように、branch と別の条件にする
export function useSelectedBranches() {
  const [branch] = useScreenParam("branch", "", anyName);
  const [base] = useScreenParam("base", "", anyName);
  const [worktree] = useScreenParam("worktree", "", (value) => value === "1");
  return {
    selected: worktree === "" ? { branch, base, worktree: false } : { branch: "", base: "", worktree: true },
    // 前の変更で選んだファイルは、次の変更にあるとは限らない
    setBranch: (name: string) => setScreenParams({ branch: name, worktree: "", file: "" }),
    setBase: (name: string) => setScreenParams({ base: name, file: "" }),
    setWorktree: () => setScreenParams({ worktree: "1", branch: "", base: "", file: "" }),
  };
}

// 1 つのブランチを選んでいる間のこと。asked は、その解析を頼んだか、ほかのタブが頼んだこと
// taken は、作業中の変更の、出した結果。編集した後に深さを変えても、この中身の結果を読む
type Visit = { key: string; again: boolean; asked: boolean; taken?: ChangesResponse };

// 深さを変えている間は、前の答えを出したままにする。ブランチを変えたら、前のブランチの答えは出さない。
// 解析は、ブランチを選ぶたびに 1 回だけ頼む。聞き直すたびに頼むと、別のブランチを見るタブどうしが、互いの解析をやめ合う。
// again は、ボタンで読み直したこと。失敗は頼み直すまで残るので、読み直したブランチが失敗していても頼む
// shown は、作業中の変更で、ほかの画面が出した結果。渡すと、解析を頼まずに、その結果を読む
export function useChanges(
  project: string,
  chosen: SelectedBranches & { shown?: ComparedCommits },
  depth: string,
  again: boolean,
): Watch {
  const { branch, base, worktree, shown } = chosen;
  const shownBase = shown?.baseCommit ?? "";
  const shownHead = shown?.headCommit ?? "";
  const key = JSON.stringify([project, branch, base, worktree, shownBase, shownHead]);
  const [held, setHeld] = useState<{ key: string; watch: Watch }>();
  const visiting = useRef<Visit>({ key, again, asked: false });
  const sent = useRef<{ visit: Visit; request: ReturnType<typeof startChanges> }>(undefined);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const selected = { branch, base, worktree };
    // 戻ってきたときも新しくする。離れている間に、結果がなくなっていることがある
    if (visiting.current.key !== key) {
      visiting.current = { key, again: false, asked: false };
    }
    const visit = visiting.current;

    // 頼んだものが届く前に読むと、まだ未解析と返る。前のブランチの分が後から届くと、新しいブランチの解析がやめられる
    async function settle() {
      const last = sent.current;
      try {
        await last?.request;
      } catch (error) {
        if (last?.visit === visit) {
          throw error;
        }
      }
    }

    const given = shownHead === "" ? undefined : { baseCommit: shownBase, headCommit: shownHead, worktree };

    // 出した結果を読む。解析は頼まない
    async function readShown(commits: ComparedCommits) {
      const data = await fetchChanges(project, selected, depth, commits);
      const { taken } = visit;
      // API は今いるブランチを返すので、比べた後に切り替えていると、違う名前になる
      return {
        data: taken && data ? { ...data, branch: taken.branch, current: taken.current } : data,
        justStarted: false,
      };
    }

    async function read() {
      await settle();
      const fixed = visit.taken ?? given;
      if (fixed) {
        return await readShown(fixed);
      }
      const data = await fetchChanges(project, selected, depth);
      if (stopped || data === null || visit.asked) {
        return { data, justStarted: false };
      }
      // ほかのタブが頼んだものも、頼んだこととする。止められたときに頼み直すと、止めたほうの解析をやめさせる
      if (data.state === "analyzing") {
        visit.asked = true;
      } else if (data.state === "notAnalyzed" || (visit.again && data.state === "failed")) {
        visit.asked = true;
        sent.current = { visit, request: startChanges(project, selected) };
        return { data: await sent.current.request, justStarted: true };
      }
      return { data, justStarted: false };
    }

    async function poll() {
      try {
        const { data, justStarted } = await read();
        if (stopped) {
          return;
        }
        if (worktree && data?.state === "analyzed") {
          visit.taken = data;
        }
        setHeld({ key, watch: data === null ? { kind: "missing" } : { kind: "read", data, justStarted } });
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
  }, [key, project, branch, base, worktree, depth, shownBase, shownHead]);

  return held?.key === key ? held.watch : { kind: "loading" };
}
