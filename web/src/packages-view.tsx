import { useCallback } from "react";

import { fetchPackages } from "./api";
import { useKeptLoaded } from "./loaded";
import { useImpactView, useTestView } from "./map-views";
import { PackageMap } from "./package-map";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

// DIR-01。選び直したときは、読み終えるまで前の図を出したままにする
export function Packages({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [selected, select] = useScreenParam("package", "", () => true);
  const [tests] = useTestView();
  const [impact] = useImpactView();
  const load = useCallback(async () => await fetchPackages(project, selected), [project, selected]);
  const state = useKeptLoaded(load);

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="パッケージの図を読み込んでいます">
          <span className="map-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="パッケージの図を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      if (state.value === "missing") {
        return (
          <StateView
            kind="empty"
            title="プロジェクトが見つかりません"
            description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
          />
        );
      }
      // NAV-04 で振り分けた後に、結果が読めなくなったとき。「解析しています」へ移すと、この起動で解析済みとした様子と食い違い、行き来が止まらない
      if (state.value === "notAnalyzed") {
        return (
          <StateView
            kind="empty"
            title="使える解析の結果がありません"
            description="保存した結果を読めませんでした。ヘッダーの「解析する」で解析し直してください。"
          />
        );
      }
      if ((state.value.packages ?? []).length === 0) {
        return (
          <StateView
            kind="empty"
            title="パッケージが 0 件です"
            description="解析した Go のファイルがありません。解析しないフォルダの指定を確かめてください。"
          />
        );
      }
      return (
        <>
          {state.value.selected === "" && impact === "show" && (
            <p className="map-hint">パッケージを押すと、直したときに影響するパッケージに色が付きます。</p>
          )}
          <PackageMap data={state.value} hideTests={tests === "hide"} colored={impact === "show"} onSelect={select} />
        </>
      );
    }
  }
}
