// 画面案 Fin-RulesChecking。「もう一度確かめる」のボタンと、確かめている間の枠
import { useEffect, useRef } from "react";
import type { ReactNode, RefObject } from "react";

import type { RulesResponse } from "./api-types";
import type { Recheck } from "./rules-recheck";

// 前の結果の行の数だけ、行の形の枠を出す
function Checking({ rows }: { rows: number }) {
  return (
    <div className="rules-card">
      <div className="rules-card-head rule-checking-head">
        <h2>ルールの確認</h2>
        <span className="rules-count">確かめています…</span>
      </div>
      <ul className="rule-rows" aria-hidden="true">
        {Array.from({ length: Math.max(rows, 1) }, (_, i) => (
          <li key={i} className="rule-row rule-checking">
            <span className="state-skeleton">
              <span />
              <span />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

// 確かめる間はボタンが消えるので、押したらフォーカスを外側に預け、出し直したボタンに戻す
function RecheckButton({ recheck, holder }: { recheck: Recheck; holder: RefObject<HTMLDivElement | null> }) {
  const ref = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const button = ref.current;
    // StateView と同じく、預けた外側の要素か BODY に居るときだけ戻す。待つ間にほかへ移っていたら奪わない
    if (recheck.refocus && button && document.activeElement?.contains(button)) {
      button.focus();
    }
  }, [recheck.refocus]);

  function run() {
    holder.current?.focus();
    recheck.run();
  }

  return (
    <button ref={ref} type="button" className="rules-recheck" onClick={run}>
      もう一度確かめる
    </button>
  );
}

// 確かめている間は、children の代わりに枠を出す。children は、見出しの行に置くボタンを受け取って、カードを返す
export function RecheckCard({
  rules,
  checking,
  recheck,
  children,
}: {
  rules: RulesResponse;
  checking: boolean;
  recheck: Recheck;
  children: (action: ReactNode) => ReactNode;
}) {
  const holder = useRef<HTMLDivElement>(null);
  const rows = (rules.state === "invalid" ? rules.problems : rules.results)?.length ?? 0;
  return (
    <div ref={holder} className="reload-holder" tabIndex={-1}>
      {checking ? <Checking rows={rows} /> : children(<RecheckButton recheck={recheck} holder={holder} />)}
      <output className="visually-hidden">{checking ? "確かめています" : recheck.refocus && "確かめました"}</output>
    </div>
  );
}
