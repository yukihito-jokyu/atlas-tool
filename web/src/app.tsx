import { useEffect, useState } from "react";

import { AnalyzeError } from "./analyze-error";
import { Analyzing } from "./analyzing";
import { readAnalysis } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { ScreenContent } from "./screen-content";
import { screenHref, useScreen, useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { ProjectAdd } from "./project-add";
import { Projects } from "./projects";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// NAV-04。解析結果を見せる画面。プロジェクトの設定は、失敗の画面の「設定を開く」で開くので入れない
const needsResult = new Set<ScreenId>(["graph", "diff", "report", "entry", "hotspot", "tour", "rules"]);

type Gate = "loading" | "error" | "missing" | "open";

function useGate(project: string): Gate {
  const [gate, setGate] = useState<Gate>("loading");

  useEffect(() => {
    let stopped = false;

    async function check() {
      try {
        const analysis = await readAnalysis(project);
        if (stopped) {
          return;
        }
        if (analysis === null) {
          setGate("missing");
        } else if (analysis.state === "analyzed" || analysis.previous !== "") {
          setGate("open");
        } else {
          // 「解析しています」が、未解析なら解析を始める。履歴に積むと、「戻る」でまた移される
          const next = analysis.state === "failed" ? "analyze-error" : "analyzing";
          globalThis.location.replace(screenHref(next, { project }));
        }
      } catch {
        if (!stopped) {
          setGate("error");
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

  switch (useGate(project)) {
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
      return <ScreenContent id={screen} project={project} />;
    }
  }
}

// プロジェクトを選んでいない URL は、選んでいない画面のメニューからも開くので、そのまま出す
function ProjectScreen({ id }: { id: ScreenId }) {
  const [project] = useScreenParam("project", "", () => true);

  if (!needsResult.has(id) || project === "") {
    return <ScreenContent id={id} project={project} />;
  }
  return <Reloadable key={project} view={GatedScreen} />;
}

export function App() {
  const screen = useScreen();

  if (screen === "projects") {
    return <Projects />;
  }

  if (screen === "project-add") {
    return <ProjectAdd />;
  }

  if (screen === "settings") {
    return (
      <NoProjectFrame>
        <ScreenContent id={screen} project="" />
      </NoProjectFrame>
    );
  }

  if (screen === "analyze-error") {
    return (
      <ProjectFrame current={screen}>
        <AnalyzeError />
      </ProjectFrame>
    );
  }

  if (screen === "analyzing") {
    return (
      <ProjectFrame current={screen}>
        <Analyzing />
      </ProjectFrame>
    );
  }

  // PRに貼る報告は、変更の確認から開くので、メニューでは変更の確認にいると示す
  return (
    <ProjectFrame current={screen === "report" ? "diff" : screen}>
      <ProjectScreen id={screen} />
    </ProjectFrame>
  );
}
