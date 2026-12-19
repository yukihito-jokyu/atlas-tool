import { useCallback } from "react";

import { fetchFileMap } from "./api";
import { FileGraph } from "./file-graph";
import { useKeptLoaded } from "./loaded";
import { useImpactView } from "./map-views";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

// MAP-06、MAP-07。選んだファイルを真ん中に、使っている側を段の数だけ左に、使われる側を右に描く
export function FileMapView({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [file] = useScreenParam("file", "", () => true);
  const [impact] = useImpactView();
  const load = useCallback(async () => await fetchFileMap(project, file), [project, file]);
  const state = useKeptLoaded(load);

  if (file === "") {
    return (
      <StateView
        kind="empty"
        title="ファイルを選んでいません"
        description="左のファイルの一覧からファイルを選ぶと、使っている側と使われる側を図に出します。"
      />
    );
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
      // 登録していないときと、使える解析結果がないときの理由は、同じ結果を読むコードの欄が出す
      if (typeof state.value === "string") {
        return null;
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
