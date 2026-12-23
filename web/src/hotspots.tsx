// 画面案 Fin-Hotspot。右に注意度の表、左に選んだファイルのコードを出す
import { useCallback, useEffect, useMemo, useState } from "react";

import { fetchHotspots } from "./api";
import type { HotspotItem } from "./api-types";
import { ChoiceMenu } from "./choice-menu";
import { HotspotCode } from "./hotspot-code";
import { emptyFilterText, testChoices, useHotspotFilter } from "./hotspot-filter";
import type { HotspotFilter } from "./hotspot-filter";
import { HotspotTable } from "./hotspot-table";
import { useLoaded } from "./loaded";
import { replaceScreenParams, screenTitles, useScreenParam } from "./screens";
import { ReloadableWith, StateView } from "./state-view";
import type { Retry } from "./state-view";

// HOT-04。総合は API の順（注意度の高い順）のまま。ほかは、同じ値のときに API の順を残すよう、安定な並べ替えをする
const sorts = [
  { value: "score", label: "総合" },
  { value: "users", label: "影響の広さ" },
  { value: "changes", label: "変更の多さ" },
] as const;
type Sort = (typeof sorts)[number]["value"];

function useSort() {
  const [param, setSort] = useScreenParam("sort", "score", (value) => sorts.some((sort) => sort.value === value));
  const sort: Sort = sorts.find(({ value }) => value === param)?.value ?? "score";
  return [sort, setSort] as const;
}

function sortedBy(hotspots: HotspotItem[], sort: Sort) {
  return sort === "score" ? hotspots : hotspots.toSorted((a, b) => b[sort] - a[sort]);
}

function SortSwitch() {
  const [sort, setSort] = useSort();
  return (
    <fieldset className="unit-switch">
      <legend>並べ方</legend>
      {sorts.map(({ value, label }) => (
        <button key={value} type="button" aria-pressed={value === sort} onClick={() => setSort(value)}>
          {label}
        </button>
      ))}
    </fieldset>
  );
}

// HOT-03。値は、API の period と同じ。text は「変更は、この 90 日の…」に入れる
const periods = [
  { value: "30d", label: "30日", text: "30 日" },
  { value: "90d", label: "90日", text: "90 日" },
  { value: "1y", label: "1年", text: "1 年" },
] as const;

function usePeriod() {
  return useScreenParam("period", "90d", (value) => periods.some((period) => period.value === value));
}

// 画面案 Fin-PeriodMenu
function PeriodMenu() {
  const [period, setPeriod] = usePeriod();
  return <ChoiceMenu name="変更を数える期間" choices={periods} value={period} onChoose={setPeriod} />;
}

// HOT-05。画面案 Fin-Hotspot の「フォルダ: すべて」「テスト: すべて」
function HotspotFilters({ folders, folder, setFolder, tests, setTests }: HotspotFilter) {
  const folderChoices = useMemo(
    () => [{ value: "", label: "すべて" }, ...folders.map((value) => ({ value, label: value }))],
    [folders],
  );
  return (
    <div className="hotspot-filters">
      <ChoiceMenu name="フォルダ" choices={folderChoices} value={folder} onChoose={setFolder} showName />
      <ChoiceMenu name="テスト" choices={testChoices} value={tests} onChoose={setTests} showName />
    </div>
  );
}

const problems = {
  missing: {
    title: "プロジェクトが見つかりません",
    description: "一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。",
  },
  notAnalyzed: {
    title: "使える解析の結果がありません",
    description: "保存した結果を読めませんでした。ヘッダーの「解析する」で解析し直してください。",
  },
};

function Loaded({ hotspots, period }: { hotspots: HotspotItem[]; period: string }) {
  const [file, setFile] = useScreenParam("file", "", () => true);
  const [sort] = useSort();
  const filter = useHotspotFilter(hotspots);
  const [count, setCount] = useState(0);
  const { matches } = filter;
  const rows = useMemo(
    () =>
      sortedBy(hotspots, sort)
        .map((hotspot, i) => ({ hotspot, rank: i + 1 }))
        .filter(({ hotspot }) => matches(hotspot)),
    [hotspots, sort, matches],
  );
  // NAV-03。URL のファイルが表にないときは、初めの値として、絞り込んだ中で注意度の最も高いファイルを選ぶ
  const selected = rows.some(({ hotspot }) => hotspot.path === file)
    ? file
    : (hotspots.find((hotspot) => matches(hotspot))?.path ?? "");

  useEffect(() => {
    if (selected !== file) {
      replaceScreenParams({ file: selected });
    }
  }, [selected, file]);

  if (hotspots.length === 0) {
    return (
      <StateView
        kind="empty"
        title="注意するファイルはありません"
        description="解析の結果に、テスト以外の Go のファイルがありません。"
      />
    );
  }
  return (
    <>
      <HotspotFilters {...filter} />
      <p className="hotspot-period">
        変更は、この {periods.find(({ value }) => value === period)?.text}のコミットで数えています。
      </p>
      {rows.length === 0 ? (
        <StateView kind="empty" title="条件に合うファイルはありません" description={emptyFilterText(filter)} />
      ) : (
        <HotspotTable hotspots={rows} selected={selected} onSelect={setFile} count={count} setCount={setCount} />
      )}
      {selected !== "" && (
        <div className="hotspot-code">
          <ReloadableWith key={selected} view={HotspotCode} args={{ file: selected }} />
        </div>
      )}
    </>
  );
}

function Body({ project, onRetry, focusRetry }: Retry & { project: string }) {
  const [period] = usePeriod();
  // 行を選ぶたびと並べ方を変えるたびに履歴を読み直さないよう、プロジェクトと期間だけで読む
  const load = useCallback(async () => await fetchHotspots(project, period), [project, period]);
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="変更の回数を数えています">
        <span className="overview-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="注意するファイルを読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。続くときは、atlas を起動した端末の記録に理由があります。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (typeof state.value === "string") {
    return <StateView kind="empty" {...problems[state.value]} />;
  }
  const hotspots = state.value.hotspots ?? [];
  return (
    <>
      {/* 履歴を読むのに時間がかかることがあるので、読み終えたことを支援技術に知らせる */}
      <output className="visually-hidden">{`${hotspots.length.toLocaleString()} ファイルの注意度を出しました`}</output>
      <Loaded hotspots={hotspots} period={state.value.period} />
    </>
  );
}

export function Hotspots({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);

  return (
    <section className="hotspots" aria-labelledby="hotspots-title">
      <div className="hotspots-head">
        <h1 id="hotspots-title">{screenTitles.hotspot}</h1>
        <SortSwitch />
        <PeriodMenu />
      </div>
      <Body project={project} onRetry={onRetry} focusRetry={focusRetry} />
    </section>
  );
}
