import { fetchVersion } from "./api";
import { FileCode } from "./file-code";
import { FileMapView } from "./file-map";
import { FileTree } from "./file-tree";
import { useLoaded } from "./loaded";
import { MapSwitches } from "./map-switches";
import { Overview } from "./overview";
import { Packages } from "./packages-view";
import { useScreenParam } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// MAP-01。関数の単位（#6）は、まだない
const units = [
  { value: "directory", label: "ディレクトリ" },
  { value: "file", label: "ファイル" },
  { value: "function", label: "関数" },
];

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

function UnitView({ unit }: { unit: string }) {
  if (unit === "directory") {
    return (
      <>
        <Reloadable view={Packages} />
        <Reloadable view={Overview} />
      </>
    );
  }
  if (unit === "file") {
    return <Reloadable view={FileMapView} />;
  }
  return (
    <StateView
      kind="empty"
      title="この単位はまだありません"
      description="今は、ディレクトリとファイルの単位を使えます。"
    />
  );
}

// MAP-02。ディレクトリとファイルの単位では、左にファイルの一覧を出す。ファイルの単位では、その右にコードを出す
function Units() {
  const [unit, setUnit] = useScreenParam("unit", "directory", (param) => units.some(({ value }) => value === param));
  const [file] = useScreenParam("file", "", () => true);

  return (
    <section className="connections" data-unit={unit} aria-labelledby="connections-title">
      {unit !== "function" && (
        <section className="file-tree" aria-label="ファイルの一覧">
          <Reloadable view={FileTree} />
        </section>
      )}
      {unit === "file" && file !== "" && (
        <div className="connections-code">
          {/* ファイルを選び直したら、読み終えるまで前のコードを出さない */}
          <Reloadable key={file} view={FileCode} />
        </div>
      )}
      <div className="connections-head">
        <h1 id="connections-title">つながり</h1>
        <fieldset className="unit-switch">
          <legend>表示の単位</legend>
          {units.map(({ value, label }) => (
            <button key={value} type="button" aria-pressed={value === unit} onClick={() => setUnit(value)}>
              {label}
            </button>
          ))}
        </fieldset>
        {unit !== "function" && <MapSwitches tests={unit === "directory"} />}
      </div>
      <div className="connections-view">
        <UnitView unit={unit} />
      </div>
    </section>
  );
}

// プロジェクトを選ばずに開いたときは、メニューの仮のリンクから来たので、名前と版を出す
export function Connections({ project }: { project: string }) {
  if (project === "") {
    return (
      <>
        <NameAndVersion />
        <DepthPlaceholder />
      </>
    );
  }
  return <Units />;
}
