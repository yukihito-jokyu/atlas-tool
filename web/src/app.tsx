import { useEffect, useRef, useState } from "react";

import { fetchVersion } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { screenTitles, useScreen, useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { StateView } from "./state-view";

type VersionState = { kind: "loading" } | { kind: "error" } | { kind: "done"; version: string };

function Version({ onRetry, focusRetry }: { onRetry: () => void; focusRetry: boolean }) {
  const [state, setState] = useState<VersionState>({ kind: "loading" });

  useEffect(() => {
    async function showVersion() {
      try {
        const { version } = await fetchVersion();
        setState({ kind: "done", version });
      } catch {
        setState({ kind: "error" });
      }
    }
    void showVersion();
  }, []);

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
      return <p>{state.version}</p>;
    }
  }
}

// つながりの中身ができるまでは、ここに名前と版を出す
function NameAndVersion() {
  // key を変えて作り直し、読み込みを初めからやり直す
  const [attempt, setAttempt] = useState(0);
  // 作り直すとボタンが消えるので、フォーカスを外側に預けて BODY に落とさない。読めた後もここに残る
  const holderRef = useRef<HTMLDivElement>(null);

  function retry() {
    holderRef.current?.focus();
    setAttempt((count) => count + 1);
  }

  return (
    <>
      <h1>atlas</h1>
      <div ref={holderRef} tabIndex={-1}>
        <Version key={attempt} onRetry={retry} focusRetry={attempt > 0} />
      </div>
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
      <StateView kind="empty" title="この画面はまだありません" description="今は「つながり」の画面だけを使えます。" />
    </>
  );
}

export function App() {
  const screen = useScreen();

  if (screen === "projects" || screen === "settings") {
    return (
      <NoProjectFrame>
        <NotYet id={screen} />
      </NoProjectFrame>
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
