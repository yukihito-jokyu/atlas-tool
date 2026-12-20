// 同じ答えの見せ方を選ぶボタン
import { useFunctionView, usePlacesView } from "./map-views";

type View = { value: string; label: string };

// FUN-02
const functionViews = [
  { value: "map", label: "図" },
  { value: "tree", label: "木" },
];

// DIF-09
const placesViews = [
  { value: "list", label: "一覧" },
  { value: "map", label: "図" },
];

function ViewSwitch({ views, view, onChange }: { views: View[]; view: string; onChange: (view: string) => void }) {
  return (
    <fieldset className="unit-switch view-switch">
      <legend>見せ方</legend>
      {views.map(({ value, label }) => (
        <button key={value} type="button" aria-pressed={value === view} onClick={() => onChange(value)}>
          {label}
        </button>
      ))}
    </fieldset>
  );
}

export function FunctionViewSwitch() {
  const [view, setView] = useFunctionView();
  return <ViewSwitch views={functionViews} view={view} onChange={setView} />;
}

export function PlacesViewSwitch() {
  const [view, setView] = usePlacesView();
  return <ViewSwitch views={placesViews} view={view} onChange={setView} />;
}
