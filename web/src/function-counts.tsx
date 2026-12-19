// FUN-06。コードの下に、図の線と同じ定義で数えた、じかにつながる関数の数を出す
import { useFunctionMap } from "./function-map-data";
import { callerToOpen } from "./function-map-model";
import { screenParamsHref, setScreenParams } from "./screens";

export function FunctionCounts() {
  const { state } = useFunctionMap();
  const data = state.kind === "done" && typeof state.value !== "string" ? state.value : undefined;
  const selected = data?.functions?.[0];
  if (data === undefined || selected === undefined) {
    return null;
  }
  const { callers, tests, callees } = data.counts;
  const caller = callerToOpen(data);
  const params = caller && {
    unit: "file",
    file: caller.file,
    function: caller.fullName,
    line: String(caller.line),
  };

  return (
    <section className="function-counts" aria-label="つながる関数の数">
      <p>
        {selected.name} を呼んでいる関数 <b>{callers.toLocaleString()}</b>{" "}
        <span>· テスト {tests.toLocaleString()}</span>
      </p>
      <p>
        {selected.name} が呼ぶ関数 <b>{callees.toLocaleString()}</b>
      </p>
      {params && (
        <a
          href={screenParamsHref(params)}
          onClick={(event) => {
            if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
              return;
            }
            event.preventDefault();
            setScreenParams(params);
          }}
        >
          呼んでいる {caller?.file.split("/").at(-1)} へ
        </a>
      )}
    </section>
  );
}
