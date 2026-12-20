// 画面案 Fin-Diff。左に変更したファイルと差分、右に影響を出す
import { ChangedFiles } from "./changed-files";
import { useChanges, useSelectedBranches } from "./changes-data";
import { failureText } from "./changes-failures";
import { ChangesHead } from "./changes-head";
import { ChangesResult } from "./changes-result";
import { useDepth } from "./map-views";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

function Body({ watch, onRetry, focusRetry }: Retry & { watch: ReturnType<typeof useChanges> }) {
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
  if (watch.kind === "loading" || watch.data.state === "analyzing") {
    const label =
      watch.kind === "loading"
        ? "変更を読み込んでいます"
        : "変える前と後のコードを解析しています。終わると、ここに結果を出します。この画面を離れても、解析は続きます。";
    return (
      <StateView kind="loading" label={label}>
        <span className="overview-skeleton" />
      </StateView>
    );
  }
  const { data } = watch;
  if (data.state === "analyzed") {
    return <ChangesResult data={data} />;
  }
  const text =
    data.state === "failed"
      ? failureText(data)
      : {
          title: "解析が途中で止まりました",
          description:
            "ブランチが動いたか、別のタブでほかのブランチを確かめたか、atlas を起動し直しました。もう一度読み込むと、解析し直します。",
        };
  return <StateView kind="error" {...text} onRetry={onRetry} focusRetry={focusRetry} />;
}

export function Changes({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const { selected } = useSelectedBranches();
  const [depth] = useDepth();
  const watch = useChanges(project, selected, depth, focusRetry);
  const data = watch.kind === "read" ? watch.data : undefined;

  return (
    <section className="changes" aria-labelledby="changes-title">
      <ChangesHead project={project} data={data} />
      {/* 解析は長くかかることがあるので、終わったことを支援技術に知らせる */}
      <output className="visually-hidden">
        {data?.state === "analyzed" && `影響する関数は ${data.counts.impacts.toLocaleString()} 件です`}
      </output>
      {(watch.kind === "loading" || watch.kind === "read") && <ChangedFiles project={project} data={data} />}
      <div className="changes-body">
        <Body watch={watch} onRetry={onRetry} focusRetry={focusRetry} />
      </div>
    </section>
  );
}
