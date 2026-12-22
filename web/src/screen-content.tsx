// 画面ごとの中身。プロジェクトを選んでいなければ、project は空
import { useEffect, useState } from "react";
import type { ComponentType } from "react";

import { fetchGitProblem } from "./api";
import { Changes } from "./changes";
import { cannotReview } from "./changes-failures";
import { Connections } from "./connections";
import { Entry } from "./entry";
import { gitProblemText } from "./git-problems";
import { Hotspots } from "./hotspots";
import { Report } from "./report";
import { screenTitles } from "./screens";
import type { ScreenId } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

function NotYet({ id }: { id: ScreenId }) {
  return (
    <>
      <h1>{screenTitles[id]}</h1>
      <StateView
        kind="empty"
        title="この画面はまだありません"
        description="今は「つながり」「変更の確認」「入口から見る」「注意するファイル」「プロジェクト」の画面だけを使えます。"
      />
    </>
  );
}

// ANA-24。変更の確認と注意するファイルは git を使うので、git を使えないプロジェクトでは、画面の代わりに理由を出す
const gitUses: Partial<Record<ScreenId, { use: string; view: ComponentType<Retry> }>> = {
  diff: { use: cannotReview, view: Changes },
  report: { use: cannotReview, view: Report },
  hotspot: { use: "変更の回数を数えられません", view: Hotspots },
};

// 理由を読めないときは、git の外と言わずに、そのまま画面を出す。読み込みは、晴天の決まりで 0.3 秒までは何も出さない
function useGitProblem(project: string) {
  const [problem, setProblem] = useState<string | null>(null);

  useEffect(() => {
    let stopped = false;

    async function check() {
      let found = "";
      try {
        found = await fetchGitProblem(project);
      } catch {
        found = "";
      }
      if (!stopped) {
        setProblem(found);
      }
    }
    void check();

    return () => {
      stopped = true;
    };
  }, [project]);

  return problem;
}

function NeedsGit({
  id,
  use,
  view,
  project,
}: {
  id: ScreenId;
  use: string;
  view: ComponentType<Retry>;
  project: string;
}) {
  const problem = useGitProblem(project);

  if (problem === null) {
    return (
      <StateView kind="loading" label="git を使えるかを確かめています">
        {null}
      </StateView>
    );
  }
  const reason = gitProblemText(problem, use);
  if (reason === undefined) {
    return <Reloadable view={view} />;
  }
  return (
    <>
      <h1>{screenTitles[id]}</h1>
      <StateView kind="empty" {...reason} />
    </>
  );
}

export function ScreenContent({ id, project }: { id: ScreenId; project: string }) {
  const git = gitUses[id];
  if (git !== undefined && project !== "") {
    return <NeedsGit id={id} {...git} project={project} />;
  }
  if (id === "graph") {
    return <Connections project={project} />;
  }
  if (id === "entry" && project !== "") {
    return <Reloadable view={Entry} />;
  }
  if (git !== undefined || id === "entry") {
    return (
      <>
        <h1>{screenTitles[id]}</h1>
        <StateView
          kind="empty"
          title="プロジェクトを選んでいません"
          description={`プロジェクトの一覧からプロジェクトを開いて、左のメニューの「${screenTitles[id === "report" ? "diff" : id]}」を押してください。`}
        />
      </>
    );
  }
  return <NotYet id={id} />;
}
