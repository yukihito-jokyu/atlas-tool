// ENT-01〜ENT-07。画面案 Fin-Entry、Fin-EntryQuotes、Fin-EntryHealth。左に選んだ関数のコード、右に入口から呼ばれる関数を出す
import { useEffect, useState } from "react";

import type { EntryItem, EntryResponse, EntryStepItem } from "./api-types";
import { EntryMenu } from "./entry-menu";
import { useEntry } from "./entry-data";
import { firstStepOf, functionCount, stepParams } from "./entry-model";
import { EntrySteps } from "./entry-steps";
import { EntryTests } from "./entry-tests";
import { FileCode } from "./file-code";
import { graphHref, replaceScreenParams, setScreenParams, useScreenParam } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// NAV-08。「つながりで見る」は、左に出しているファイルを選んだ「つながり」（ファイル）へ移る
function EntryCode(retry: Retry) {
  const [file] = useScreenParam("file", "", () => true);
  return (
    <FileCode
      {...retry}
      look={{
        hint: "下線の名前を押すと、定義先のコードをここに出します。",
        foot: (
          <p className="entry-code-foot">
            <span>右で選んだ関数のコードを表示しています。</span>
            <a href={graphHref({ unit: "file", file })}>つながりで見る</a>
          </p>
        ),
      }}
    />
  );
}

// 解析の結果に宣言のない関数は、コードを出せない
function select(step: EntryStepItem) {
  if (step.fn.file !== "") {
    setScreenParams(stepParams(step));
  }
}

function Steps({ entry, data }: { entry: EntryItem; data: EntryResponse }) {
  const [file] = useScreenParam("file", "", () => true);
  const [fn] = useScreenParam("function", "", () => true);
  const [line] = useScreenParam("line", "", () => true);
  const steps = data.steps ?? [];
  const first = firstStepOf(entry, steps);
  const selected = steps.findIndex(
    ({ fn: { fullName, line: start } }) => fullName === fn && (line === "" || String(start) === line),
  );

  // 初めは、受け付ける関数のコードを出す。開いたときに画面が決めるので、履歴に積まない。
  // コードの型の名前を押すと、関数を選ばずにファイルを開くので、ファイルがあれば決め直さない
  useEffect(() => {
    if (file === "" && first !== undefined && first.fn.file !== "") {
      replaceScreenParams(stepParams(first));
    }
  }, [file, first]);

  if (steps.length === 0) {
    return (
      <>
        <StateView
          kind="empty"
          title="この入口から呼ばれる関数は、リポジトリの中に見つかりません"
          description="受け付ける関数が、標準ライブラリか外の部品の関数か、1 つに決められない登録です。"
        />
        <EntryTests entry={entry} data={data} />
      </>
    );
  }

  return (
    <>
      <section className="entry-card" aria-labelledby="entry-steps-title">
        <div className="entry-card-head">
          <h2 id="entry-steps-title">呼ばれる順</h2>
          <span className="entry-hint">上から順に進みます。右は呼んでいる行です</span>
          <span className="entry-count">関数 {functionCount(steps).toLocaleString()}</span>
        </div>
        <EntrySteps steps={steps} selected={selected} onSelect={select} />
      </section>
      <EntryTests entry={entry} data={data} />
    </>
  );
}

// NAV-06、ANA-07、ANA-08。解析（internal/adapter/gosource）が見つけられる登録の書き方。解析で増やしたら、ここも増やす
function EntryForms() {
  return (
    <dl className="entry-forms">
      <dt>net/http</dt>
      <dd>
        <code>http.Handle</code>、<code>http.HandleFunc</code>と、<code>ServeMux</code>の<code>Handle</code>、
        <code>HandleFunc</code>
      </dd>
      <dt>Gin</dt>
      <dd>
        <code>GET</code>、<code>POST</code>、<code>PUT</code>、<code>PATCH</code>、<code>DELETE</code>、
        <code>HEAD</code>、<code>OPTIONS</code>、<code>Any</code>、<code>Handle</code>、<code>Match</code>、
        <code>Static</code>、<code>StaticFile</code>、<code>NoRoute</code>、<code>NoMethod</code>。<code>Group</code>
        の接頭辞はパスにつなげます
      </dd>
    </dl>
  );
}

function Body({ data }: { data: EntryResponse }) {
  const entries = data.entries ?? [];
  const entry = entries[data.selected];
  if (entries.length === 0) {
    return (
      <StateView
        kind="empty"
        title="入口が見つかりません"
        description="次の書き方の登録を探しましたが、読み取れる登録はありませんでした。ほかの書き方で登録した入口は、ここに出ません。"
      >
        <EntryForms />
      </StateView>
    );
  }
  if (entry === undefined) {
    return (
      <StateView
        kind="empty"
        title="URL の入口が解析の結果にありません"
        description="コードを変えた後なら、ヘッダーの「解析する」で解析し直してください。ほかの入口は、上のメニューから選べます。"
      />
    );
  }
  return <Steps key={data.selected} entry={entry} data={data} />;
}

function Head({ data }: { data: EntryResponse | undefined }) {
  const entries = data?.entries ?? [];
  return (
    <div className="entry-head">
      <h1 id="entry-title">入口から見る</h1>
      {entries.length > 0 && data && <EntryMenu entries={entries} selected={data.selected} />}
      {data && <span className="entry-total">入口 {entries.length.toLocaleString()}</span>}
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

function Main({ state, onRetry, focusRetry }: Retry & { state: ReturnType<typeof useEntry> }) {
  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="入口を読み込んでいます">
        <span className="overview-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="入口を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (typeof state.value === "string") {
    return <StateView kind="empty" {...problems[state.value]} />;
  }
  return <Body data={state.value} />;
}

export function Entry({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [file] = useScreenParam("file", "", () => true);
  const state = useEntry(project);
  const data = state.kind === "done" && typeof state.value !== "string" ? state.value : undefined;
  // 入口を選び直して読み込む間も、メニューのボタンを残し、フォーカスを失わせない
  const [shown, setShown] = useState(data);
  if (data !== undefined && data !== shown) {
    setShown(data);
  }
  const hasCode = file !== "" && data !== undefined && data.selected >= 0;

  return (
    <section className="entry" aria-labelledby="entry-title" data-code={hasCode || undefined}>
      {hasCode && (
        <div className="entry-code">
          <Reloadable key={file} view={EntryCode} />
        </div>
      )}
      <div className="entry-main">
        <Head data={data ?? shown} />
        <Main state={state} onRetry={onRetry} focusRetry={focusRetry} />
      </div>
    </section>
  );
}
