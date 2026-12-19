import { FileMapView } from "./file-map";
import { FunctionMapView } from "./function-map";
import { FunctionMapProvider, useFunctionMapState } from "./function-map-data";
import { MapSwitches } from "./map-switches";
import { useFunctionView } from "./map-views";
import { Overview } from "./overview";
import { Packages } from "./packages-view";
import { useScreenParam } from "./screens";
import { CodePane, OpenButtons, TreePane } from "./side-panes";
import { Reloadable } from "./state-view";

// MAP-01
const units = [
  { value: "directory", label: "ディレクトリ" },
  { value: "file", label: "ファイル" },
  { value: "function", label: "関数" },
];

// FUN-02
const views = [
  { value: "map", label: "図" },
  { value: "tree", label: "木" },
];

function ViewSwitch() {
  const [view, setView] = useFunctionView();
  return (
    <fieldset className="unit-switch view-switch">
      <legend>見せ方</legend>
      {views.map(({ value, label }) => (
        <button key={value} type="button" aria-pressed={value === view} onClick={() => setView(value)}>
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
  return <Reloadable view={FunctionMapView} />;
}

// MAP-02。左にファイルの一覧を出す。ファイルと関数の単位では、その右にコードを出す
export function Units() {
  const [unit, setUnit] = useScreenParam("unit", "directory", (param) => units.some(({ value }) => value === param));
  const [file] = useScreenParam("file", "", () => true);
  const functionMap = useFunctionMapState(unit === "function");
  const hasPanes = unit !== "directory";

  return (
    <FunctionMapProvider value={functionMap}>
      <section className="connections" data-unit={unit} aria-labelledby="connections-title">
        <TreePane foldable={hasPanes} />
        {hasPanes && file !== "" && <CodePane file={file} />}
        <div className="connections-head">
          {hasPanes && <OpenButtons hasCode={file !== ""} />}
          <h1 id="connections-title">つながり</h1>
          <fieldset className="unit-switch">
            <legend>表示の単位</legend>
            {units.map(({ value, label }) => (
              <button key={value} type="button" aria-pressed={value === unit} onClick={() => setUnit(value)}>
                {label}
              </button>
            ))}
          </fieldset>
          {unit === "function" && <ViewSwitch />}
          <MapSwitches unit={unit} />
        </div>
        <div className="connections-view">
          <UnitView unit={unit} />
        </div>
      </section>
    </FunctionMapProvider>
  );
}
