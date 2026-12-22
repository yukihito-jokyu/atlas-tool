// REP-02。含める内容の選び方と、選んだものを含めた報告の並び
import { createContext, useCallback, useMemo } from "react";

import { fetchFileDiff } from "./api";
import type { ChangesResponse } from "./api-types";
import { useLoaded } from "./loaded";
import { excerptFiles, excerptFilesOf, reportOf } from "./report-text";
import type { Block, FileExcerpt } from "./report-text";
import { useScreenParam } from "./screens";

// 変更した関数がなければ、報告の代わりに、変更の確認と同じ理由を出す
export function canReport(data: ChangesResponse | undefined): data is ChangesResponse {
  return data?.state === "analyzed" && data.counts.changed > 0;
}

// 写すボタンは見出しの横に、下書きは結果の欄に出すので、同じ文を両方に渡す
export const DraftContext = createContext<Block[]>([]);

// 選んだものは、図のスイッチと同じく URL に入れる（NAV-03）。既定の値のときは入れない
const views = new Set(["show", "hide"]);
const isView = (value: string) => views.has(value);

function useSwitch(label: string, name: string, initial: "show" | "hide") {
  const other = initial === "show" ? "hide" : "show";
  const [view, setView] = useScreenParam(name, initial, isView);
  const on = view === "show";
  const set = (next: boolean) => setView(next === (initial === "show") ? "" : other);
  return { label, on, set };
}

// 差分は、変更の確認が出した結果のコミットで読む。抜粋を含めないときは読まない
function useExcerpt(project: string, data: ChangesResponse | undefined, on: boolean) {
  const { baseCommit = "", headCommit = "", worktree = false } = data ?? {};
  const files = on && data ? excerptFilesOf(data).slice(0, excerptFiles).join("\n") : "";
  const load = useCallback(
    async () =>
      await Promise.all(
        (files === "" ? [] : files.split("\n")).map(async (file): Promise<FileExcerpt> => {
          const diff = await fetchFileDiff(project, { baseCommit, headCommit, worktree }, file);
          // 比べた結果やプロジェクトがもうなければ、抜粋のない文を写さないよう、読めなかったことにする
          if (!diff || diff.problem) {
            throw new Error(`diff ${file}: ${diff?.problem ?? "not found"}`);
          }
          return { file, diff };
        }),
      ),
    [project, baseCommit, headCommit, worktree, files],
  );
  return useLoaded(load);
}

export function useIncludes() {
  return [
    useSwitch("テストの有無", "tested", "show"),
    useSwitch("届く入口", "entries", "show"),
    useSwitch("コードの抜粋", "excerpt", "hide"),
  ] as const;
}

// data は、報告を作れる結果。作れなければ undefined を渡す
export function useReportDraft(project: string, data: ChangesResponse | undefined) {
  const [tested, entries, excerpt] = useIncludes();
  const loaded = useExcerpt(project, data, excerpt.on);
  const blocks = useMemo(
    () =>
      data ? reportOf(data, { tested: tested.on, entries: entries.on, excerpt: excerpt.on ? loaded : undefined }) : [],
    [data, tested.on, entries.on, excerpt.on, loaded],
  );
  // 抜粋を読み終えるまでと、読めなかったときは、抜粋のない文を写さない
  return { blocks, ready: !excerpt.on || loaded.kind === "done" };
}
