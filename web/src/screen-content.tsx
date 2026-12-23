// 画面ごとの中身。プロジェクトを選んでいなければ、project は空
import { Changes } from "./changes";
import { cannotReview } from "./changes-failures";
import { Connections } from "./connections";
import { Entry } from "./entry";
import { gitProblemText, useGitProblem } from "./git-problems";
import { Hotspots } from "./hotspots";
import { Report } from "./report";
import { screenTitles } from "./screens";
import type { ScreenId } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { ReloadableView } from "./state-view";
import { Tour } from "./tour";

function NotYet({ id }: { id: ScreenId }) {
  return (
    <>
      <h1>{screenTitles[id]}</h1>
      <StateView
        kind="empty"
        title="この画面はまだありません"
        description="今は「つながり」「変更の確認」「入口から見る」「注意するファイル」「読む順番」「プロジェクトの設定」「プロジェクト」「全体の設定」の画面だけを使えます。"
      />
    </>
  );
}

// ANA-24。変更の確認と注意するファイルは git を使うので、git を使えないプロジェクトでは、画面の代わりに理由を出す
const gitUses: Partial<Record<ScreenId, { use: string; view: ReloadableView }>> = {
  diff: { use: cannotReview, view: Changes },
  report: { use: cannotReview, view: Report },
  hotspot: { use: "変更の回数を数えられません", view: Hotspots },
};

// git を使わず、プロジェクトの解析の結果だけで出す画面
const needsProject: Partial<Record<ScreenId, ReloadableView>> = { entry: Entry, tour: Tour };

function NeedsGit({ id, use, view, project }: { id: ScreenId; use: string; view: ReloadableView; project: string }) {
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
  const view = needsProject[id];
  if (view !== undefined && project !== "") {
    return <Reloadable view={view} />;
  }
  if (git !== undefined || view !== undefined) {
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
