// 「変更の確認」の見出しと、比べるブランチ
import type { ChangesResponse } from "./api-types";
import { BranchMenu } from "./branch-menu";
import { commitsText } from "./branch-texts";
import { useSelectedBranches } from "./changes-data";
import { screenTitles } from "./screens";

// 読めないときも、失敗したときも、選び直せるように、メニューを出す
export function ChangesHead({ project, data }: { project: string; data: ChangesResponse | undefined }) {
  const { selected, setBranch, setBase } = useSelectedBranches();
  const shown = { branch: selected.branch || (data?.branch ?? ""), base: selected.base || (data?.base ?? "") };

  return (
    <div className="connections-head">
      <h1 id="changes-title">{screenTitles.diff}</h1>
      <BranchMenu
        project={project}
        {...shown}
        selectedBase={selected.base}
        // 選んでいなくても、もう出ているものなら、履歴に積まない
        onBranch={(name) => name !== shown.branch && setBranch(name)}
        onBase={(name) => name !== shown.base && setBase(name)}
      />
      {data && data.state !== "failed" && <p className="changes-commits">{commitsText(data)}</p>}
    </div>
  );
}
