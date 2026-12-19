import { useCallback, useEffect } from "react";

import { fetchFileMap } from "./api";
import { MapProblem } from "./file-code";
import { FileGraph } from "./file-graph";
import { FirstFile } from "./first-file";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { useImpactView } from "./map-views";
import { rememberFile } from "./remembered-file";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function isUnreadable(state: Loaded<unknown>) {
  return state.kind === "done" && typeof state.value === "string";
}

// MAP-06、MAP-07。選んだファイルを真ん中に、使っている側を段の数だけ左に、使われる側を右に描く
export function FileMapView({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [file] = useScreenParam("file", "", () => true);
  const [impact] = useImpactView();
  const load = useCallback(async () => await fetchFileMap(project, file), [project, file]);
  const state = useLoaded(load);
  const shown = state.kind === "done" && typeof state.value !== "string" ? state.value.selected : "";

  useEffect(() => {
    if (shown !== "") {
      rememberFile(project, shown);
    }
  }, [project, shown]);

  if (file === "" && !isUnreadable(state)) {
    return <FirstFile project={project} onRetry={onRetry} focusRetry={focusRetry} />;
  }
  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="ファイルの図を読み込んでいます">
          <span className="map-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="ファイルの図を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      if (typeof state.value === "string") {
        return <MapProblem problem={state.value} />;
      }
      if (state.value.selected === "") {
        return (
          <StateView
            kind="empty"
            title="図に出せるファイルがありません"
            description="URL のファイルが解析の結果にありません。左のファイルの一覧から選んでください。"
          />
        );
      }
      return <FileGraph data={state.value} colored={impact === "show"} />;
    }
  }
}
