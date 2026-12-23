import { DepthMenu } from "./depth-menu";
import { useImpactView, useTestView } from "./map-views";

export function Switch({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <label className="map-switch">
      {label}
      <input
        type="checkbox"
        role="switch"
        checked={checked}
        aria-checked={checked}
        onChange={(event) => onChange(event.target.checked)}
      />
    </label>
  );
}

// 画面案のとおり、単位の切り替えの右端に置く。テストを隠す（DIR-06）のはディレクトリの単位だけ、
// たどる深さ（FUN-03）は関数の単位だけ
export function MapSwitches({ unit }: { unit: string }) {
  const [testView, setTests] = useTestView();
  const [impact, setImpact] = useImpactView();

  return (
    <div className="map-switches">
      {unit === "directory" && (
        <Switch label="テストを隠す" checked={testView === "hide"} onChange={(on) => setTests(on ? "hide" : "show")} />
      )}
      <Switch
        label="影響範囲を色で示す"
        checked={impact === "show"}
        onChange={(on) => setImpact(on ? "show" : "hide")}
      />
      {unit === "function" && <DepthMenu />}
    </div>
  );
}
