// 画面案 Fin-Report。変更の確認の結果を、PR のコメントに貼る Markdown にする（REP-01、REP-02、REP-03）
import { ChangedFiles } from "./changed-files";
import { ChangesBody } from "./changes-body";
import { useChanges, useSelectedBranches } from "./changes-data";
import { CopyButton } from "./copy-button";
import { useDepth } from "./map-views";
import { canReport, DraftContext, useReportDraft } from "./report-draft";
import { reportMarkdown } from "./report-text";
import { ReportResult } from "./report-view";
import { replaceScreenParams, screenTitles, useSameParamsHref, useScreenParam } from "./screens";
import type { Retry } from "./state-view";

// API と同じく、40 桁か 64 桁の 16 進数だけをコミットとする
const isCommit = (value: string) => /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/iu.test(value);
const noCommits = { baseCommit: "", headCommit: "" };

// 作業中の変更で、変更の確認が出した結果。片方しかなければ、比べたものが決まらないので、両方を無視する（NAV-03）
function useShownCommits(worktree: boolean) {
  const [baseCommit] = useScreenParam("baseCommit", "", isCommit);
  const [headCommit] = useScreenParam("headCommit", "", isCommit);
  return worktree && baseCommit !== "" && headCommit !== "" ? { baseCommit, headCommit, worktree } : undefined;
}

export function Report({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const { selected } = useSelectedBranches();
  const [depth] = useDepth();
  const shown = useShownCommits(selected.worktree);
  const watch = useChanges(project, { ...selected, shown }, depth, focusRetry);
  const data = watch.kind === "read" ? watch.data : undefined;
  const backHref = useSameParamsHref("diff", noCommits);
  const moved = selected.worktree && data?.problem === "worktreeMoved";
  const { blocks, ready } = useReportDraft(project, canReport(data) ? data : undefined);

  // 比べた結果がもうなければ、URL の結果を外して、今の中身で調べ直す。残すと、同じ古い結果を読み続ける
  function again() {
    if (moved) {
      replaceScreenParams(noCommits);
    }
    onRetry();
  }

  return (
    <section className="changes report" aria-labelledby="report-title">
      <div className="connections-head">
        <h1 id="report-title">{screenTitles.report}</h1>
        <span className="report-actions">
          <a className="report-back" href={backHref}>
            {screenTitles.diff}へ戻る
          </a>
          {moved && (
            <button type="button" className="changes-again" onClick={again}>
              調べ直す
            </button>
          )}
          {canReport(data) && (
            <CopyButton
              label="写す"
              what={screenTitles.report}
              textOf={() => reportMarkdown(blocks)}
              disabled={!ready}
            />
          )}
        </span>
      </div>
      {(watch.kind === "loading" || watch.kind === "read") && <ChangedFiles project={project} data={data} />}
      <div className="changes-body">
        <DraftContext value={blocks}>
          <ChangesBody watch={watch} onRetry={again} focusRetry={focusRetry} result={ReportResult} />
        </DraftContext>
      </div>
    </section>
  );
}
