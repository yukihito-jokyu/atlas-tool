import { useBranches } from "./call-branches";
import { MapProblem } from "./file-code";
import { useFollowSelected } from "./follow-selected";
import { useFunctionMap } from "./function-map-data";
import { idOf } from "./function-map-model";
import { FunctionView } from "./function-view";
import type { Views } from "./function-view";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function FunctionMapState({ views, onRetry, focusRetry }: Retry & { views: Views }) {
  const { state, reload } = useFunctionMap();

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="関数の図を読み込んでいます">
          <span className="map-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="関数の図を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={() => {
            reload();
            onRetry();
          }}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      return typeof state.value === "string" ? (
        <MapProblem problem={state.value} />
      ) : (
        <FunctionView data={state.value} views={views} />
      );
    }
  }
}

// FUN-01、FUN-02。図は、選んだ関数を真ん中に、呼んでいる側を段の数だけ左に、呼ばれる側を右に描く
export function FunctionMapView({ onRetry, focusRetry }: Retry) {
  const { state } = useFunctionMap();
  const selected = state.kind === "done" && typeof state.value !== "string" ? state.value.functions?.[0] : undefined;
  const id = selected && idOf(selected);
  const { view, follow } = useFollowSelected(id);
  const branches = useBranches(id);

  return (
    <div ref={view}>
      <FunctionMapState views={{ follow, branches }} onRetry={onRetry} focusRetry={focusRetry} />
    </div>
  );
}
