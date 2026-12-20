import { fetchVersion } from "./api";
import { useLoaded } from "./loaded";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";
import { Units } from "./units";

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

function NameAndVersion() {
  return (
    <>
      <h1>atlas</h1>
      <Reloadable view={Version} />
    </>
  );
}

// プロジェクトを選ばずに開いたときは、選んでいない画面のメニューから来たので、名前と版を出す
export function Connections({ project }: { project: string }) {
  if (project === "") {
    return <NameAndVersion />;
  }
  return <Units />;
}
