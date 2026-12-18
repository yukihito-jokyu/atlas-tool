import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";

import { EmptyIcon, ErrorIcon } from "./icons";

// 晴天の Skeleton の決まり。これより早く終わる読み込みで枠を出すと、ちらつく
const loadingDelayMs = 300;

export type StateViewProps =
  | { kind: "empty"; title: string; description: string }
  // children は、読み込んだ後に出る部品と同じ大きさの、中身のない要素。output の中に置くので span などにする
  | { kind: "loading"; label: string; children: ReactNode }
  // focusRetry は、読み直しても失敗したときに、押したボタンへフォーカスを戻すためのもの
  | { kind: "error"; title: string; description: string; onRetry: () => void; focusRetry?: boolean };

function Loading({ label, children }: { label: string; children: ReactNode }) {
  const [shown, setShown] = useState(false);

  useEffect(() => {
    const timer = setTimeout(() => setShown(true), loadingDelayMs);
    return () => clearTimeout(timer);
  }, []);

  // 支援技術が中身の変化を読み上げるよう、role が status の output は待つ間も置いておく
  return (
    <output className="state-loading">
      {shown && (
        <>
          <span className="state-skeleton" aria-hidden="true">
            {children}
          </span>
          <span className="state-loading-label">{label}</span>
        </>
      )}
    </output>
  );
}

export function StateView(props: StateViewProps) {
  const retryRef = useRef<HTMLButtonElement>(null);
  const focusRetry = props.kind === "error" && props.focusRetry === true;

  useEffect(() => {
    const button = retryRef.current;
    // 押した後にフォーカスを預けた外側の要素か BODY に居るときだけ戻す。待つ間にほかへ移っていたら奪わない
    if (focusRetry && button && document.activeElement?.contains(button)) {
      button.focus();
    }
  }, [focusRetry]);

  if (props.kind === "loading") {
    return <Loading label={props.label}>{props.children}</Loading>;
  }

  const isError = props.kind === "error";
  return (
    <div className={isError ? "state-view state-error" : "state-view"} role={isError ? "alert" : undefined}>
      <span className="state-icon">{isError ? <ErrorIcon /> : <EmptyIcon />}</span>
      <h2>{props.title}</h2>
      <p>{props.description}</p>
      {isError && (
        <button ref={retryRef} type="button" onClick={props.onRetry}>
          もう一度読み込む
        </button>
      )}
    </div>
  );
}
