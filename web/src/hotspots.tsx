// 画面案 Fin-Hotspot。右に注意度の表、左に選んだファイルのコードを出す
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { fetchHotspots } from "./api";
import type { HotspotItem } from "./api-types";
import { Badge } from "./call-badge";
import { ChoiceMenu } from "./choice-menu";
import { HotspotCode } from "./hotspot-code";
import { WarningIcon } from "./icons";
import { useLoaded } from "./loaded";
import { replaceScreenParams, screenTitles, useScreenParam } from "./screens";
import { ReloadableWith, StateView } from "./state-view";
import type { Retry } from "./state-view";

// HOT-06。先に出す件数と、「続きを見る」で足す件数
const pageSize = 20;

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

// HOT-07。「使っているファイル 4 × 変更 9回 × テストなし 1.5」
function calculationOf({ users, changes, tested }: HotspotItem) {
  const terms = [`使っているファイル ${users.toLocaleString()}`, `変更 ${changes.toLocaleString()}回`];
  return (tested ? terms : [...terms, "テストなし 1.5"]).join(" × ");
}

function TestBadge({ tested }: { tested: boolean }) {
  return tested ? (
    <Badge kind="test" text="あり" />
  ) : (
    <span className="call-badge" data-kind="untested">
      <WarningIcon />
      なし
    </span>
  );
}

type TableProps = {
  hotspots: HotspotItem[];
  selected: string;
  onSelect: (path: string) => void;
};

// 選んだファイルが上位 20 件の外でも、開き直したときと「戻る」で、その行まで出す
function HotspotTable({ hotspots, selected, onSelect }: TableProps) {
  const [count, setCount] = useState(pageSize);
  const [focusAt, setFocusAt] = useState(-1);
  // 履歴の「戻る」「進む」で並べ方が変わっても、フォーカスを置いた行を消さない
  const [focused, setFocused] = useState("");
  const body = useRef<HTMLTableSectionElement>(null);
  const index = Math.max(...[selected, focused].map((file) => hotspots.findIndex(({ path }) => path === file)));
  const needed = Math.ceil((index + 1) / pageSize) * pageSize;
  // 一度出した行は、選び直しても履歴を行き来しても減らさない。減らすと、行に置いたフォーカスが消える
  if (needed > count) {
    setCount(needed);
  }
  const shown = Math.min(hotspots.length, Math.max(count, needed));

  // 押したボタンは、続きを出し切ると消えるので、足した最初の行へフォーカスを移す
  useEffect(() => {
    if (focusAt >= 0) {
      body.current?.querySelectorAll("button")[focusAt]?.focus();
    }
  }, [focusAt]);

  return (
    <div className="hotspot-table">
      <table>
        <thead>
          <tr>
            <th scope="col">順</th>
            <th scope="col">ファイル</th>
            <th scope="col">テスト</th>
            <th scope="col">注意度</th>
          </tr>
        </thead>
        <tbody ref={body}>
          {hotspots.slice(0, shown).map((hotspot, i) => (
            <tr
              key={hotspot.path}
              data-selected={hotspot.path === selected || undefined}
              // 行のどこを押しても選ぶ。キーボードでは、行の中のボタンで選ぶ
              onClick={() => onSelect(hotspot.path)}
            >
              <td className="hotspot-rank">{i + 1}</td>
              <td className="hotspot-file">
                <button
                  type="button"
                  aria-current={hotspot.path === selected || undefined}
                  onFocus={() => setFocused(hotspot.path)}
                  onBlur={() => setFocused("")}
                >
                  {hotspot.path}
                </button>
                <span className="hotspot-calc">{calculationOf(hotspot)}</span>
              </td>
              <td>
                <TestBadge tested={hotspot.tested} />
              </td>
              <td className="hotspot-score">{Number(hotspot.score).toLocaleString()}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="hotspot-more">
        {hotspots.length.toLocaleString()}ファイル中 {shown.toLocaleString()}件
        {shown < hotspots.length && (
          <button
            type="button"
            onClick={() => {
              setCount(shown + pageSize);
              setFocusAt(shown);
            }}
          >
            続きを見る
          </button>
        )}
      </div>
    </div>
  );
}

function Loaded({ hotspots, period }: { hotspots: HotspotItem[]; period: string }) {
  const [file, setFile] = useScreenParam("file", "", () => true);
  const [sort] = useSort();
  const rows = useMemo(() => sortedBy(hotspots, sort), [hotspots, sort]);
  // NAV-03。URL のファイルが表にないときは、初めの値として、注意度の最も高いファイルを選ぶ
  const selected = hotspots.some(({ path }) => path === file) ? file : (hotspots[0]?.path ?? "");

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
      <p className="hotspot-period">
        変更は、この {periods.find(({ value }) => value === period)?.text} のコミットで数えています。
      </p>
      <HotspotTable hotspots={rows} selected={selected} onSelect={setFile} />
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
