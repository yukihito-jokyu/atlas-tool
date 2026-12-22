import { useEffect, useRef, useState } from "react";
import type { ComponentType, ReactNode } from "react";

import { EmptyIcon, ErrorIcon } from "./icons";

// 晴天の Skeleton の決まり。これより早く終わる読み込みで枠を出すと、ちらつく
const loadingDelayMs = 300;

export type StateViewProps =
  // children は、文の後に続ける説明で、一覧などに使う
  | { kind: "empty"; title: string; description: string; children?: ReactNode }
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
      {props.kind === "empty" && props.children}
      {isError && (
        <button ref={retryRef} type="button" onClick={props.onRetry}>
          もう一度読み込む
        </button>
      )}
    </div>
  );
}

export type Retry = { onRetry: () => void; focusRetry: boolean };
// Reloadable で読み込みをやり直せる部品
export type ReloadableView = ComponentType<Retry>;

// 読み込む部品を view で、その部品に渡すものを args で受け取り、「もう一度読み込む」で作り直して、読み込みを初めからやり直す
export function ReloadableWith<T extends object>({ view: View, args }: { view: ComponentType<Retry & T>; args: T }) {
  const [attempt, setAttempt] = useState(0);
  // 作り直すとボタンが消えるので、フォーカスを外側に預けて BODY に落とさない。読めた後もここに残る
  const holderRef = useRef<HTMLDivElement>(null);

  function retry() {
    holderRef.current?.focus();
    setAttempt((count) => count + 1);
  }

  return (
    <div ref={holderRef} className="reload-holder" tabIndex={-1}>
      <View key={attempt} {...args} onRetry={retry} focusRetry={attempt > 0} />
    </div>
  );
}

export function Reloadable({ view }: { view: ReloadableView }) {
  return <ReloadableWith view={view} args={{}} />;
}
