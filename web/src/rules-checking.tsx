// 画面案 Fin-RulesChecking。「もう一度確かめる」のボタンと、確かめている間の枠
import { useEffect, useRef } from "react";
import type { ReactNode } from "react";

import type { RulesResponse } from "./api-types";
import type { Renewed } from "./loaded";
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
function RecheckButton({ recheck }: { recheck: Recheck }) {
  const ref = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const button = ref.current;
    // StateView と同じく、預けた外側の要素か BODY に居るときだけ戻す。待つ間にほかへ移っていたら奪わない
    if (recheck.refocus && button && document.activeElement?.contains(button)) {
      button.focus({ preventScroll: true });
    }
  }, [recheck.refocus]);

  return (
    <button ref={ref} type="button" className="rules-recheck" onClick={recheck.run}>
      もう一度確かめる
    </button>
  );
}

// 確かめている間は、children の代わりに枠を出す。children は、見出しの行に置くボタンを受け取って、カードを返す。
// 見出しの行の折り返しとルールの行の高さは幅と中身で変わり、枠では合わせられないので、
// 押す前の欄を見えないまま置いて高さを保ち、その上に枠を重ねる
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
  const rows = (rules.state === "invalid" ? rules.problems : rules.results)?.length ?? 0;
  if (!checking) {
    return children(<RecheckButton recheck={recheck} />);
  }
  return (
    <div className="rule-checking-over">
      <Checking rows={rows} />
      {/* 見えないので押せない。ボタンと同じ所に文字を置き、見出しの行を同じ高さにする */}
      <div className="rule-checking-kept">
        {children(
          <button type="button" className="rules-recheck">
            もう一度確かめる
          </button>,
        )}
      </div>
    </div>
  );
}

// 確かめ直した答えによっては、ルールの欄ごと替わる。フォーカスを預ける要素と読み上げは、答えが何でも残す。
// 確かめ直せなかったときは、StateView が知らせて「もう一度読み込む」へフォーカスを移すので、読み上げない
export function RecheckHolder({
  state,
  recheck,
  children,
}: {
  state: Renewed<unknown>;
  recheck: Recheck;
  children: ReactNode;
}) {
  const checking = state.kind === "done" && state.renewing;
  return (
    <div ref={recheck.holder} className="reload-holder" tabIndex={-1}>
      {children}
      <output className="visually-hidden">
        {checking ? "確かめています" : recheck.refocus && state.kind === "done" && "確かめました"}
      </output>
    </div>
  );
}
