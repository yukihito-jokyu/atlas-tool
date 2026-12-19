import type { FunctionMapResponse } from "./api-types";
import { MapProblem } from "./file-code";
import { useFollowSelected } from "./follow-selected";
import { FunctionGraph } from "./function-graph";
import { useFunctionMap } from "./function-map-data";
import { idOf } from "./function-map-model";
import { depths } from "./map-views";
import { ReachedEntries } from "./reached-entries";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function NoFunction() {
  const [file] = useScreenParam("file", "", () => true);
  const [fn] = useScreenParam("function", "", () => true);

  if (fn !== "") {
    return (
      <StateView
        kind="empty"
        title="図に出せる関数がありません"
        description="URL の関数が解析の結果にありません。左の一覧からファイルを選ぶか、コードの関数の名前を押してください。"
      />
    );
  }
  return file === "" ? (
    <StateView
      kind="empty"
      title="関数を選んでいません"
      description="ほかの関数から呼ばれている関数がありません。左の一覧からファイルを選ぶと、その中の関数を図に出します。"
    />
  ) : (
    <StateView
      kind="empty"
      title="このファイルには関数がありません"
      description="左の一覧から、関数のあるファイルを選んでください。"
    />
  );
}

function Shown({ data, follow }: { data: FunctionMapResponse; follow: () => void }) {
  const selected = data.functions?.[0];
  if (selected === undefined) {
    return <NoFunction />;
  }
  // すべてのとき、data.depth は 0 で、どれにも当たらない
  const limit = depths.find(({ value }) => value === String(data.depth));
  return (
    <div className="function-map">
      <FunctionGraph data={data} selected={selected} follow={follow} />
      {limit && data.functions?.some(({ depth }) => depth === data.depth) && (
        <p className="map-hint">
          呼んでいる側は、{limit.label}
          を出しています。その先があれば、「すべて」を選ぶと見られます。届く入口は、どの深さでも最後までたどって探します。
        </p>
      )}
      <ReachedEntries key={idOf(selected)} entries={data.entries ?? []} />
    </div>
  );
}

function FunctionMapState({ follow, onRetry, focusRetry }: Retry & { follow: () => void }) {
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
        <Shown data={state.value} follow={follow} />
      );
    }
  }
}

// FUN-01。選んだ関数を真ん中に、呼んでいる側を段の数だけ左に、呼ばれる側を右に描く
export function FunctionMapView({ onRetry, focusRetry }: Retry) {
  const { state } = useFunctionMap();
  const selected = state.kind === "done" && typeof state.value !== "string" ? state.value.functions?.[0] : undefined;
  const { view, follow } = useFollowSelected(selected && idOf(selected));

  return (
    <div ref={view}>
      <FunctionMapState follow={follow} onRetry={onRetry} focusRetry={focusRetry} />
    </div>
  );
}
