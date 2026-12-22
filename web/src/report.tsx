// 画面案 Fin-Report。変更の確認の結果を、PR のコメントに貼る Markdown にする（REP-01、REP-03）
import type { ChangesResponse } from "./api-types";
import { ChangedFiles } from "./changed-files";
import { ChangesBody } from "./changes-body";
import { useChanges, useSelectedBranches } from "./changes-data";
import { unchangedText } from "./changes-unchanged";
import { CopyButton } from "./copy-button";
import { useDepth } from "./map-views";
import { reportMarkdown, reportOf } from "./report-text";
import type { Block, Inline } from "./report-text";
import { replaceScreenParams, screenTitles, useSameParamsHref, useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function Inlines({ inlines }: { inlines: Inline[] }) {
  return inlines.map(({ kind, value }, i) =>
    // 並びは変わらず、同じ文が何度も出る
    // oxlint-disable-next-line react/no-array-index-key
    kind === "code" ? <code key={i}>{value}</code> : value,
  );
}

// GitHub が Markdown を表示するのと同じ要素で描く
function BlockView({ block }: { block: Block }) {
  switch (block.kind) {
    case "heading": {
      return <h3>{block.text}</h3>;
    }
    case "title": {
      return <h2>{block.text}</h2>;
    }
    case "paragraph": {
      return (
        <p>
          <Inlines inlines={block.inlines} />
        </p>
      );
    }
    case "list": {
      return (
        <ul>
          {block.items.map((item, i) => (
            // oxlint-disable-next-line react/no-array-index-key
            <li key={i}>
              <Inlines inlines={item} />
            </li>
          ))}
        </ul>
      );
    }
    case "command": {
      return (
        <pre>
          <code>{block.value}</code>
        </pre>
      );
    }
  }
}

// 変更した関数がなければ、報告の代わりに、変更の確認と同じ理由を出す
function canReport(data: ChangesResponse | undefined): data is ChangesResponse {
  return data?.state === "analyzed" && data.counts.changed > 0;
}

function ReportResult({ data }: { data: ChangesResponse }) {
  if (!canReport(data)) {
    return <StateView kind="empty" {...unchangedText(data)} />;
  }
  return (
    <>
      <section className="report-draft" aria-label="報告の下書き">
        {reportOf(data).map((block, i) => (
          // oxlint-disable-next-line react/no-array-index-key
          <BlockView key={i} block={block} />
        ))}
      </section>
      <p className="report-note">
        変更の確認の結果を、PR のコメントにそのまま貼れる文にします。レビューする人も同じ一覧で確かめられます。
      </p>
    </>
  );
}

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
            <CopyButton label="写す" what={screenTitles.report} textOf={() => reportMarkdown(reportOf(data))} />
          )}
        </span>
      </div>
      {(watch.kind === "loading" || watch.kind === "read") && <ChangedFiles project={project} data={data} />}
      <div className="changes-body">
        <ChangesBody watch={watch} onRetry={again} focusRetry={focusRetry} result={ReportResult} />
      </div>
    </section>
  );
}
