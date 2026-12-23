import { useEffect, useState } from "react";

import { readAnalysis } from "./analysis-api";
import { defaultProjectSettings, ProjectDefaultsContext } from "./project-defaults";
import type { ProjectDefaults } from "./project-defaults";
import { ProjectSettings } from "./project-settings";
import { ScreenContent } from "./screen-content";
import { screenHref, useScreen, useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { fetchSettings } from "./settings-api";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// NAV-04。解析結果を見せる画面。プロジェクトの設定は、失敗の画面の「設定を開く」で開くので入れない
const needsResult = new Set<ScreenId>(["graph", "diff", "report", "entry", "hotspot", "tour", "rules"]);

// open では、URL に深さと期間がないときに使う、プロジェクトの設定の初めの値（SET-03）も持つ
type Gate = { kind: "loading" | "error" | "missing" } | { kind: "open"; defaults: ProjectDefaults };

function useGate(project: string): Gate {
  const [gate, setGate] = useState<Gate>({ kind: "loading" });

  useEffect(() => {
    let stopped = false;

    async function check() {
      try {
        // 初めの値で描いてから設定の値で描き直すと、同じ図を 2 回読むので、開く前に読む。
        // 設定を読めなくても結果は見られるので、画面案の初めの値で開く
        const [analysis, settings] = await Promise.all([
          readAnalysis(project),
          fetchSettings(project).catch(() => null),
        ]);
        if (stopped) {
          return;
        }
        if (analysis === null) {
          setGate({ kind: "missing" });
        } else if (analysis.state === "analyzed" || analysis.previous !== "") {
          setGate({ kind: "open", defaults: settings ?? defaultProjectSettings });
        } else {
          // 「解析しています」が、未解析なら解析を始める。履歴に積むと、「戻る」でまた移される
          const next = analysis.state === "failed" ? "analyze-error" : "analyzing";
          globalThis.location.replace(screenHref(next, { project }));
        }
      } catch {
        if (!stopped) {
          setGate({ kind: "error" });
        }
      }
    }
    void check();

    return () => {
      stopped = true;
    };
  }, [project]);

  return gate;
}

function GatedScreen({ onRetry, focusRetry }: Retry) {
  const screen = useScreen();
  const [project] = useScreenParam("project", "", () => true);

  const gate = useGate(project);
  switch (gate.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="解析の結果を読み込んでいます">
          {null}
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="解析の結果を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "missing": {
      return (
        <StateView
          kind="empty"
          title="プロジェクトが見つかりません"
          description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
        />
      );
    }
    case "open": {
      return (
        <ProjectDefaultsContext value={gate.defaults}>
          <ScreenContent id={screen} project={project} />
        </ProjectDefaultsContext>
      );
    }
  }
}

// プロジェクトを選んでいない URL は、選んでいない画面のメニューからも開くので、そのまま出す
export function ProjectScreen({ id }: { id: ScreenId }) {
  const [project] = useScreenParam("project", "", () => true);

  if (id === "project-settings") {
    // プロジェクトを切り替えたら、前のプロジェクトの欄の値を引き継がない
    return <ProjectSettings key={project} project={project} />;
  }
  if (!needsResult.has(id) || project === "") {
    return <ScreenContent id={id} project={project} />;
  }
  return <Reloadable key={project} view={GatedScreen} />;
}
