import { useCallback } from "react";

import { fetchProjects } from "./api";
import { useLoaded } from "./loaded";
import { SettingsForm } from "./project-settings-form";
import { screenTitles } from "./screens";
import { fetchSettings } from "./settings-api";
import { ReloadableWith, StateView } from "./state-view";
import type { Retry } from "./state-view";

// 一覧から外す確かめに、場所と解析の様子が要るので、一覧も読む
async function loadProject(project: string) {
  const [settings, projects] = await Promise.all([fetchSettings(project), fetchProjects()]);
  const item = projects.find(({ name }) => name === project);
  return settings === null || item === undefined ? null : { settings, item };
}

function Loaded({ project, onRetry, focusRetry }: { project: string } & Retry) {
  const load = useCallback(async () => await loadProject(project), [project]);
  const state = useLoaded(load);

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="設定を読み込んでいます">
          {null}
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="設定を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      return state.value === null ? (
        <StateView
          kind="empty"
          title="プロジェクトが見つかりません"
          description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
        />
      ) : (
        <SettingsForm {...state.value} />
      );
    }
  }
}

// SET-03、SET-04。画面案 Fin-ProjectSettings。解析の結果を使わないので、未解析でも失敗でも開ける
export function ProjectSettings({ project }: { project: string }) {
  return (
    <div className="project-settings">
      <h1>{screenTitles["project-settings"]}</h1>
      {project === "" ? (
        <StateView
          kind="empty"
          title="プロジェクトを選んでいません"
          description="プロジェクトの一覧からプロジェクトを開いて、左のメニューの「プロジェクトの設定」を押してください。"
        />
      ) : (
        <ReloadableWith view={Loaded} args={{ project }} />
      )}
    </div>
  );
}
