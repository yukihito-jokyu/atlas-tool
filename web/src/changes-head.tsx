// 「変更の確認」の見出しと、比べるブランチ
import type { ChangesResponse } from "./api-types";
import { BranchMenu } from "./branch-menu";
import { commitsText } from "./branch-texts";
import { useSelectedBranches } from "./changes-data";
import { screenTitles, useSameParamsHref } from "./screens";

type ChangesHeadProps = { project: string; data: ChangesResponse | undefined; onRetry: () => void };

function Compared({ data }: { data: ChangesResponse }) {
  const last = `${data.branch === "" ? "" : `${data.branch} の`}最後のコミットと`;
  // 結果を出した後に編集しても変わらないので、今の中身を見ているとは書かない
  const compared = data.state === "analyzed" ? "比べた結果です" : "比べています";
  return <p className="changes-commits">{data.worktree ? `${last}${compared}` : commitsText(data)}</p>;
}

// 報告に書く変更した関数がないときは、作っても理由しか出ない
// 作業中の変更は、出した後に編集していることがあるので、今の中身でなく、出した結果を報告にする
function ReportLink({ data }: { data: ChangesResponse | undefined }) {
  const shown: Record<string, string> = data?.worktree
    ? { baseCommit: data.baseCommit, headCommit: data.headCommit }
    : {};
  const href = useSameParamsHref("report", shown);
  if (data?.state !== "analyzed" || data.counts.changed === 0) {
    return null;
  }
  return (
    <a className="changes-report" href={href}>
      {screenTitles.report}を作る
    </a>
  );
}

// 読めないときも、失敗したときも、選び直せるように、メニューを出す
export function ChangesHead({ project, data, onRetry }: ChangesHeadProps) {
  const { selected, setBranch, setBase, setWorktree } = useSelectedBranches();
  const { worktree } = selected;
  const found = { branch: "", base: "", ...data };
  const shown = { branch: selected.branch || found.branch, base: selected.base || found.base, worktree };

  return (
    <div className="connections-head">
      <h1 id="changes-title">{screenTitles.diff}</h1>
      <BranchMenu
        project={project}
        {...shown}
        selectedBase={selected.base}
        // 選んでいなくても、もう出ているものなら、履歴に積まない
        onBranch={(name) => (worktree || name !== shown.branch) && setBranch(name)}
        onBase={(name) => name !== shown.base && setBase(name)}
        onWorktree={() => !worktree && setWorktree()}
      />
      {data && data.state !== "failed" && <Compared data={data} />}
      {/* ファイルを直しても、結果はひとりでに変わらない */}
      {worktree && (data?.state === "analyzed" || data?.problem === "worktreeMoved") && (
        <button type="button" className="changes-again" onClick={onRetry}>
          調べ直す
        </button>
      )}
      <ReportLink data={data} />
    </div>
  );
}
