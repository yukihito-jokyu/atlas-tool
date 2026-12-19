import { useImpactView, useTestView } from "./map-views";

function Switch({ label, checked, onChange }: { label: string; checked: boolean; onChange: (on: boolean) => void }) {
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

// 画面案のとおり、単位の切り替えの右端に置く。テストを隠す（DIR-06）のは、ディレクトリの単位だけ
export function MapSwitches({ tests }: { tests: boolean }) {
  const [testView, setTests] = useTestView();
  const [impact, setImpact] = useImpactView();

  return (
    <div className="map-switches">
      {tests && (
        <Switch label="テストを隠す" checked={testView === "hide"} onChange={(on) => setTests(on ? "hide" : "show")} />
      )}
      <Switch
        label="影響範囲を色で示す"
        checked={impact === "show"}
        onChange={(on) => setImpact(on ? "show" : "hide")}
      />
    </div>
  );
}
