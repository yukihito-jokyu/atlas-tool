import { AnalyzeError } from "./analyze-error";
import { Analyzing } from "./analyzing";
import { fetchVersion } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { screenTitles, useScreen, useScreenParam } from "./screens";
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
      {screen === "graph" ? (
        <>
          <NameAndVersion />
          <DepthPlaceholder />
        </>
      ) : (
        <NotYet id={screen} />
      )}
    </ProjectFrame>
  );
}
