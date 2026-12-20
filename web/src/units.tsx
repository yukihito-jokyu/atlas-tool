import { FileMapView } from "./file-map";
import { FunctionMapView } from "./function-map";
import { FunctionMapProvider, useFunctionMapState } from "./function-map-data";
import { MapSwitches } from "./map-switches";
import { Overview } from "./overview";
import { Packages } from "./packages-view";
import { useScreenParam } from "./screens";
import { CodePane, OpenButtons, TreePane } from "./side-panes";
import { Reloadable } from "./state-view";
import { FunctionViewSwitch } from "./view-switch";

// MAP-01
const units = [
  { value: "directory", label: "ディレクトリ" },
  { value: "file", label: "ファイル" },
  { value: "function", label: "関数" },
];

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
          {unit === "function" && <FunctionViewSwitch />}
          <MapSwitches unit={unit} />
        </div>
        <div className="connections-view">
          <UnitView unit={unit} />
        </div>
      </section>
    </FunctionMapProvider>
  );
}
