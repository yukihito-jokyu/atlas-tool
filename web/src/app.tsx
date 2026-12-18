import { useEffect, useState } from "react";

import { AnalyzeError } from "./analyze-error";
import { Analyzing } from "./analyzing";
import { fetchVersion, readAnalysis } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { screenHref, screenTitles, useScreen, useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { useLoaded } from "./loaded";
import { ProjectAdd } from "./project-add";
import { Projects } from "./projects";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

function Version({ onRetry, focusRetry }: Retry) {
  const state = useLoaded(fetchVersion);

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="版を読み込んでいます">
          <span className="version-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="版を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      return <p>{state.value.version}</p>;
    }
  }
}

// つながりの中身ができるまでは、ここに名前と版を出す
function NameAndVersion() {
  return (
    <>
      <h1>atlas</h1>
      <Reloadable view={Version} />
    </>
  );
}

const depths = [
  { value: "1", label: "1 段だけ" },
  { value: "3", label: "3 段まで" },
  { value: "all", label: "すべて" },
];

// FUN-03 の深さのメニューができるまで、NAV-03 の条件を URL に入れる動きを確かめるための仮の切り替え
function DepthPlaceholder() {
  const [current, setParam] = useScreenParam("depth", "1", (param) => depths.some(({ value }) => value === param));

  return (
    <fieldset>
      <legend>たどる深さ</legend>
      {depths.map(({ value, label }) => (
        <button key={value} type="button" aria-pressed={value === current} onClick={() => setParam(value)}>
          {label}
        </button>
      ))}
    </fieldset>
  );
}

function NotYet({ id }: { id: ScreenId }) {
  return (
    <>
      <h1>{screenTitles[id]}</h1>
      <StateView
        kind="empty"
        title="この画面はまだありません"
        description="今は「つながり」と「プロジェクト」の画面だけを使えます。"
      />
    </>
  );
}

// NAV-04。解析結果を見せる画面。プロジェクトの設定は、失敗の画面の「設定を開く」で開くので入れない
const needsResult = new Set<ScreenId>(["graph", "diff", "entry", "hotspot", "tour", "rules"]);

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

function ScreenContent({ id }: { id: ScreenId }) {
  if (id === "graph") {
    return (
      <>
        <NameAndVersion />
        <DepthPlaceholder />
      </>
    );
  }
  return <NotYet id={id} />;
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
      return <ScreenContent id={screen} />;
    }
  }
}

// プロジェクトを選んでいない URL は、メニューの仮のリンクからも開くので、そのまま出す
function ProjectScreen({ id }: { id: ScreenId }) {
  const [project] = useScreenParam("project", "", () => true);

  if (!needsResult.has(id) || project === "") {
    return <ScreenContent id={id} />;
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
        <NotYet id={screen} />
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

  return (
    <ProjectFrame current={screen}>
      <ProjectScreen id={screen} />
    </ProjectFrame>
  );
}
