import { useCallback, useId } from "react";

import { fetchOverview } from "./api";
import type { OverviewResponse, WidePackageItem } from "./api-types";
import { CircleCheckIcon, WarningIcon } from "./icons";
import { useLoaded } from "./loaded";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

// 循環が多いと一覧が図より長くなるので、初めのこの数だけを出し、残りは数で示す
const shownCycles = 10;
// 名前を並べるのは、この数まで
const shownNames = 3;
// 2 つだけのときは、画面案のとおり「と」でつなぐ
const pair = 2;

function namesOf(dirs: string[], joiner: string) {
  const shown = dirs.slice(0, shownNames).join(dirs.length === pair ? joiner : "、");
  return dirs.length > shownNames ? `${shown} ほか ${dirs.length - shownNames}` : shown;
}

// 画面案の「order と auth が import。さらに handler、cmd/api まで届きます」
function reachOf({ direct, indirect }: WidePackageItem) {
  const users = `${namesOf(direct ?? [], " と ")} が import`;
  return (indirect ?? []).length === 0 ? users : `${users}。さらに ${namesOf(indirect ?? [], "、")} まで届きます`;
}

function Totals({ data }: { data: OverviewResponse }) {
  const cycles = (data.cycles ?? []).length;
  const items = [
    { label: "パッケージ", value: data.packages },
    { label: "ファイル", value: data.files },
    { label: "関数(テスト以外)", value: data.functions },
  ];
  return (
    <ul className="overview-totals" aria-label="全体の数">
      {items.map(({ label, value }) => (
        <li key={label}>
          <span className="overview-label">{label}</span>
          <span className="overview-value">{value.toLocaleString()}</span>
        </li>
      ))}
      <li>
        <span className="overview-label">循環する依存</span>
        <span className="overview-value">
          {cycles.toLocaleString()}
          <span className="overview-cycle-state" data-found={cycles > 0 ? "" : undefined}>
            {cycles > 0 ? <WarningIcon /> : <CircleCheckIcon />}
            {cycles > 0 ? "あり" : "なし"}
          </span>
        </span>
      </li>
    </ul>
  );
}

// 画面案に循環がある場合の形はないので、影響が広いパッケージと同じカードに経路を並べる
function Cycles({ cycles }: { cycles: string[][] }) {
  const titleId = useId();
  const hidden = cycles.length - shownCycles;
  return (
    <section className="overview-card" aria-labelledby={titleId}>
      <div className="overview-card-head">
        <h2 id={titleId}>循環する依存</h2>
        <span>フォルダを上の階層でまとめたときの import の経路</span>
      </div>
      <ul className="overview-cycles">
        {cycles.slice(0, shownCycles).map((cycle) => (
          <li key={cycle.join("\n")}>{cycle.join(" → ")}</li>
        ))}
      </ul>
      {hidden > 0 && <p className="overview-more">ほか {hidden.toLocaleString()} 本</p>}
    </section>
  );
}

function WidePackages({ items }: { items: WidePackageItem[] }) {
  const titleId = useId();
  const [selected, select] = useScreenParam("package", "", () => true);
  return (
    <section className="overview-card" aria-labelledby={titleId}>
      <div className="overview-card-head">
        <h2 id={titleId}>直すと影響が広いパッケージ</h2>
        <span>import をたどった数</span>
      </div>
      {items.length === 0 && (
        <p className="overview-more">ほかのパッケージから import されているパッケージがありません。</p>
      )}
      {items.map((item, index) => (
        <button
          key={item.path}
          type="button"
          className="overview-wide"
          aria-pressed={item.path === selected}
          title={item.path}
          onClick={() => select(item.path)}
        >
          <span className="overview-wide-text">
            <b>{item.dir}</b>
            <span>{reachOf(item)}</span>
          </span>
          <span className="overview-reach" data-first={index === 0 ? "" : undefined}>
            {((item.direct ?? []).length + (item.indirect ?? []).length).toLocaleString()}パッケージ
          </span>
        </button>
      ))}
    </section>
  );
}

// DIR-03、DIR-04。選んだパッケージに依らないので、図と別に 1 度だけ読む
export function Overview({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const load = useCallback(async () => await fetchOverview(project), [project]);
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="全体の数を読み込んでいます">
        <span className="overview-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="全体の数を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  // パッケージが 0 件のときと、結果を読めないときの理由は、図の側に出す
  if (state.value === null || state.value.packages === 0) {
    return null;
  }
  const cycles = (state.value.cycles ?? []).map((cycle) => cycle ?? []);
  return (
    <div className="overview">
      <Totals data={state.value} />
      {cycles.length > 0 && <Cycles cycles={cycles} />}
      <WidePackages items={state.value.widePackages ?? []} />
    </div>
  );
}
