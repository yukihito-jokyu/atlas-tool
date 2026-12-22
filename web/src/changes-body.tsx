// 「変更の確認」と「PRに貼る報告」の右側。結果が出ていないときは、どちらも同じ様子を出す
import type { ComponentType } from "react";

import type { ChangesResponse } from "./api-types";
import type { useChanges } from "./changes-data";
import { failureText } from "./changes-failures";
import { ChangesAnalyzing } from "./changes-progress";
import { analyzingText } from "./changes-texts";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function Skeleton({ label }: { label: string }) {
  return (
    <StateView kind="loading" label={label}>
      <span className="overview-skeleton" />
    </StateView>
  );
}

type BodyProps = Retry & { watch: ReturnType<typeof useChanges>; result: ComponentType<{ data: ChangesResponse }> };

// result は、解析の結果を出す
export function ChangesBody({ watch, onRetry, focusRetry, result: Result }: BodyProps) {
  if (watch.kind === "missing") {
    return (
      <StateView
        kind="empty"
        title="プロジェクトが見つかりません"
        description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
      />
    );
  }
  if (watch.kind === "error") {
    return (
      <StateView
        kind="error"
        title="変更を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (watch.kind === "loading") {
    return <Skeleton label="変更を読み込んでいます" />;
  }
  const { data } = watch;
  if (data.progress) {
    // 頼んだばかりの解析は、すぐに終わることがある。次に聞いても終わっていなければ、進み具合を出す
    return watch.justStarted ? <Skeleton label={analyzingText} /> : <ChangesAnalyzing progress={data.progress} />;
  }
  if (data.state === "analyzed") {
    return <Result data={data} />;
  }
  const moved = data.worktree ? "作業中のフォルダが変わったか" : "ブランチが動いたか";
  const text =
    data.state === "failed"
      ? failureText(data)
      : {
          title: "解析が途中で止まりました",
          description: `${moved}、別のタブでほかのブランチを確かめたか、atlas を起動し直しました。もう一度読み込むと、解析し直します。`,
        };
  return <StateView kind="error" {...text} onRetry={onRetry} focusRetry={focusRetry} />;
}
