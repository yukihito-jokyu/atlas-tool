// 関数の単位の、図か木と、その下に出すもの
import type { FunctionMapResponse, MapFunction } from "./api-types";
import type { useBranches } from "./call-branches";
import { CallTree } from "./call-tree";
import { FunctionGraph } from "./function-graph";
import { FunctionPlaces } from "./function-places";
import { idOf } from "./function-map-model";
import { depths, useCallSide, useFunctionView } from "./map-views";
import { ReachedEntries } from "./reached-entries";
import { setScreenParams, useScreenParam } from "./screens";
import { StateView } from "./state-view";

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

// 選んだ上限の段に関数があり、その先を出していないかもしれないときの、深さの名前
function cutAt({ functions, depth: limit }: FunctionMapResponse) {
  // すべてのとき、limit は 0 で、どれにも当たらない
  const found = depths.find(({ value }) => value === String(limit));
  return functions?.some(({ depth }) => depth === limit) ? found?.label : undefined;
}

// どこまで出しているか
function Range({ name, cut }: { name: string; cut: string | undefined }) {
  const [view] = useFunctionView();
  const [side] = useCallSide();

  if (view === "tree" && side === "callees") {
    return (
      <p className="map-hint">
        呼ばれる側は、{name} がじかに呼ぶ関数だけを出しています。たどる深さで変わるのは、呼んでいる側だけです。
      </p>
    );
  }
  return cut === undefined ? null : (
    <p className="map-hint">
      呼んでいる側は、{cut}
      を出しています。その先があれば、「すべて」を選ぶと見られます。届く入口は、どの深さでも最後までたどって探します。
    </p>
  );
}

export type Views = { follow: () => void; branches: ReturnType<typeof useBranches> };

export function FunctionView({ data, views: { follow, branches } }: { data: FunctionMapResponse; views: Views }) {
  const [view] = useFunctionView();
  const selected = data.functions?.[0];
  if (selected === undefined) {
    return <NoFunction />;
  }
  const cut = cutAt(data);

  // follow は、図か木か一覧で選び直すことを知らせる
  function select(fn: MapFunction) {
    if (selected !== undefined && idOf(fn) !== idOf(selected)) {
      follow();
    }
    setScreenParams({ file: fn.file, function: fn.fullName, line: String(fn.line) });
  }

  return (
    <div className="map-stack">
      {view === "tree" ? (
        <CallTree data={data} name={selected.name} {...branches} onSelect={select} />
      ) : (
        <FunctionGraph data={data} selected={selected} onSelect={select} />
      )}
      <Range name={selected.name} cut={cut} />
      <ReachedEntries key={idOf(selected)} entries={data.entries ?? []} />
      <FunctionPlaces data={data} name={selected.name} cut={cut} onSelect={select} />
    </div>
  );
}
