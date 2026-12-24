// 画面案 Fin-Rules。左に atlas.yml、右にルールごとの結果と層の図を出す
import { useCallback, useRef } from "react";
import type { ReactNode } from "react";

import type { RuleItem, RuleProblemItem, RulesResponse } from "./api-types";
import { CircleCheckIcon, InfoIcon, ViolatedIcon } from "./icons";
import { RulesExample } from "./rules-example";
import {
  problemText,
  keptCount,
  keptText,
  ruleState,
  uncheckedText,
  unreadableText,
  violatedImports,
} from "./rules-texts";
import type { RuleState } from "./rules-texts";
import { RecheckCard, RecheckHolder } from "./rules-checking";
import { useRecheck } from "./rules-recheck";
import type { Recheck } from "./rules-recheck";
import { hasPlaces, useOpenedPlace } from "./rules-places";
import type { OpenedPlace } from "./rules-places";
import { ViolationCode, ViolationPlaces } from "./rules-violation";
import { graphHref, screenTitles, useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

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

// NAV-07。色だけで分けないよう、印の形と札の文でも示す
const states: Record<RuleState, { icon: ReactNode; badge: (rule: RuleItem) => string }> = {
  kept: { icon: <CircleCheckIcon />, badge: () => "守れています" },
  violated: { icon: <ViolatedIcon />, badge: (rule) => `${(rule.violations ?? []).length.toLocaleString()}件の違反` },
  unchecked: { icon: <InfoIcon />, badge: () => "確かめていません" },
};

// import の違反の原因の行は、理由の下の違反の場所から開く（RUL-06）。テストがないパッケージは、理由から「つながり」で開く
function Reason({ rule, state }: { rule: RuleItem; state: RuleState }) {
  if (state === "unchecked") {
    return uncheckedText;
  }
  if (state === "kept") {
    return keptText(rule);
  }
  if (rule.kind !== "has-test") {
    return violatedImports(rule);
  }
  return (
    <>
      テストがない:{" "}
      {(rule.violations ?? []).map(({ package: path, dir }, i) => (
        <span key={path}>
          {i > 0 && "、"}
          <a href={graphHref({ package: path })}>{dir}</a>
        </span>
      ))}
    </>
  );
}

function RuleRow({ rule, opened }: { rule: RuleItem; opened: OpenedPlace | null }) {
  const state = ruleState(rule);
  const { icon, badge } = states[state];
  return (
    <li className="rule-row" data-state={state}>
      <span className="rule-mark">{icon}</span>
      <span className="rule-text">
        <b>{rule.name}</b>
        <span className="rule-reason">
          <Reason rule={rule} state={state} />
        </span>
      </span>
      <span className="rule-badge">{badge(rule)}</span>
      <ViolationPlaces rule={rule} opened={opened} />
    </li>
  );
}

function RuleList({ results, opened, action }: { results: RuleItem[]; opened: OpenedPlace | null; action: ReactNode }) {
  return (
    <div className="rules-card">
      <div className="rules-card-head">
        <h2 id="rules-check-title">ルールの確認</h2>
        <span className="rules-count">{keptCount(results)}</span>
        {action}
      </div>
      <ul className="rule-rows" aria-labelledby="rules-check-title">
        {results.map((rule, i) => (
          // 同じ名前のルールも書けるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <RuleRow key={i} rule={rule} opened={opened} />
        ))}
      </ul>
    </div>
  );
}

// RUL-04。上の層から順に、同じ層のフォルダは 1 段に、atlas.yml に書いた順で並べる
function LayerMap({ layers }: { layers: string[][] }) {
  return (
    <div className="rules-card">
      <div className="rules-card-head">
        <h2 id="rules-layers-title">層</h2>
        <span className="rules-count">上から順に、下の層だけを使います</span>
      </div>
      {layers.length === 0 ? (
        <p className="rules-empty">atlas.yml に layers を書いていないので、層の図はありません。</p>
      ) : (
        <ol className="rule-layers" aria-labelledby="rules-layers-title">
          {layers.map((folders, i) => (
            // 同じフォルダは 2 つの層に書けないので、先頭のフォルダで見分けられる
            <li key={folders[0]}>
              <span className="rule-layer-number">{i + 1}</span>
              <ul className="rule-folders">
                {folders.map((folder) => (
                  <li key={folder}>{folder}</li>
                ))}
              </ul>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

// RUL-08。行がわからない誤りは、行を出さない
function ProblemList({ problems: found, action }: { problems: RuleProblemItem[]; action: ReactNode }) {
  return (
    <div className="rules-card">
      <div className="rules-card-head">
        <h2 id="rules-problems-title">atlas.yml の書き方が違います</h2>
        <span className="rules-count">直すまで、ルールは確かめません</span>
        {action}
      </div>
      <ul className="rule-problems" aria-labelledby="rules-problems-title">
        {found.map((problem, i) => (
          // 同じ行に同じ誤りが 2 つ出ることもあるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <li key={i}>
            {problem.line > 0 && <span className="rule-problem-line">{problem.line}行目</span>}
            <span>{problemText(problem)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

// YAML の部品と同じく、CRLF、CR、LF、NEL、U+2028、U+2029 を改行として数える
const lineBreak = /\r\n|[\n\r\u0085\u2028\u2029]/u;
const lastLineBreak = /(?:\r\n|[\n\r\u0085\u2028\u2029])$/u;

// 書き方の誤りの行には、色のほかに左の線と読み上げの文で印を付ける。
// 誤りは、最後の改行の後の空の行を指すこともあるので、印を付ける行まで出す
function RuleSource({ source, marked, count }: { source: string; marked: ReadonlySet<number>; count: string }) {
  const lines = source.replace(lastLineBreak, "").split(lineBreak);
  const last = Math.max(lines.length, ...marked);
  while (lines.length < last) {
    lines.push("");
  }
  return (
    <section className="rules-file" aria-label="ルールの設定">
      <div className="rules-file-head">
        <b>atlas.yml</b>
        <span className="rules-count">{count}</span>
      </div>
      <ol className="rules-lines" aria-label="atlas.yml の中身">
        {lines.map((text, i) => {
          const line = i + 1;
          const isMarked = marked.has(line);
          return (
            // oxlint-disable-next-line react/no-array-index-key
            <li key={i} data-marked={isMarked || undefined}>
              <span className="rules-line-number" aria-hidden="true">
                {line}
              </span>
              <code className={text.trimStart().startsWith("#") ? "rules-comment" : undefined}>
                {isMarked && <span className="visually-hidden">誤りのある行: </span>}
                {text}
              </code>
            </li>
          );
        })}
      </ol>
      <p className="rules-file-note">ルールはリポジトリに置いた設定ファイルで決めます。</p>
    </section>
  );
}

const noLines: ReadonlySet<number> = new Set();

function Loaded({ rules, checking, recheck }: { rules: RulesResponse; checking: boolean; recheck: Recheck }) {
  const results = rules.results ?? [];
  const found = rules.problems ?? [];
  const invalid = rules.state === "invalid";
  const opened = useOpenedPlace(results);
  // 開いた違反のコードの欄が消えるときは、フォーカスを左の欄に預けて BODY に落とさない
  const side = useRef<HTMLDivElement>(null);
  const onLeave = useCallback(() => side.current?.focus({ preventScroll: true }), []);
  return (
    <div className="rules">
      <div ref={side} className="rules-side" tabIndex={-1}>
        {opened === null ? (
          <RuleSource
            source={rules.source}
            marked={invalid ? new Set(found.map(({ line }) => line)) : noLines}
            count={invalid ? `誤り ${found.length.toLocaleString()}` : `ルール ${results.length.toLocaleString()}`}
          />
        ) : (
          <ViolationCode opened={opened} onLeave={onLeave} />
        )}
      </div>
      <section className="rules-check" aria-labelledby="rules-title">
        <h1 id="rules-title">{screenTitles.rules}</h1>
        <RecheckCard rules={rules} checking={checking} recheck={recheck}>
          {(action) =>
            invalid ? (
              <ProblemList problems={found} action={action} />
            ) : (
              <RuleList results={results} opened={opened} action={action} />
            )
          }
        </RecheckCard>
        {!invalid && (
          <>
            {hasPlaces(results) && <p className="rules-places-note">違反の場所を押すと、原因の行を左に開きます。</p>}
            <LayerMap layers={(rules.layers ?? []).map((layer) => layer ?? [])} />
          </>
        )}
      </section>
    </div>
  );
}

function Unreadable({ reason }: { reason: string }) {
  return <StateView kind="empty" title="atlas.yml を読めません" description={unreadableText(reason)} />;
}

// 読めるまでは、見出しの下に様子を出す。読めたら、画面案のとおり、見出しを右の欄の上に置く
function Titled({ children }: { children: ReactNode }) {
  return (
    <section className="rules-state" aria-labelledby="rules-title">
      <h1 id="rules-title">{screenTitles.rules}</h1>
      {children}
    </section>
  );
}

function Body({ state, recheck, onRetry, focusRetry }: Retry & ReturnType<typeof useRecheck>) {
  if (state.kind === "loading") {
    return (
      <Titled>
        <StateView kind="loading" label="ルールを確かめています">
          <span className="overview-skeleton" />
        </StateView>
      </Titled>
    );
  }
  if (state.kind === "error") {
    return (
      <Titled>
        <StateView
          kind="error"
          title="ルールを確かめられませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。続くときは、atlas を起動した端末の記録に理由があります。"
          onRetry={onRetry}
          // 確かめ直せなかったときも、消えた「もう一度確かめる」の代わりに、このボタンへフォーカスを移す
          focusRetry={focusRetry || recheck.refocus}
        />
      </Titled>
    );
  }
  if (typeof state.value === "string") {
    return (
      <Titled>
        <StateView kind="empty" {...problems[state.value]} />
      </Titled>
    );
  }
  if (state.value.state === "missing") {
    return (
      <Titled>
        <RulesExample example={state.value.example} />
      </Titled>
    );
  }
  if (state.value.state === "unreadable") {
    return (
      <Titled>
        <Unreadable reason={state.value.unreadable} />
      </Titled>
    );
  }
  return <Loaded rules={state.value} checking={state.renewing} recheck={recheck} />;
}

export function Rules({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const { state, recheck } = useRecheck(project);
  return (
    <RecheckHolder state={state} recheck={recheck}>
      <Body state={state} recheck={recheck} onRetry={onRetry} focusRetry={focusRetry} />
    </RecheckHolder>
  );
}
