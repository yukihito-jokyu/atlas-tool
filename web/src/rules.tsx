// 構造のルールの画面。読めるまでと、atlas.yml やプロジェクトがないときの様子を出し、読めたら Fin-Rules の画面を出す
import type { ReactNode } from "react";

import { RulesExample } from "./rules-example";
import { Loaded } from "./rules-loaded";
import { unreadableText } from "./rules-texts";
import { RecheckHolder } from "./rules-checking";
import { useRecheck } from "./rules-recheck";
import { screenTitles, useScreenParam } from "./screens";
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
