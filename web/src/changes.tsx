// 画面案 Fin-Diff。左に変更したファイルと差分、右に影響を出す
import { ChangedFiles } from "./changed-files";
import { ChangesBody } from "./changes-body";
import { useChanges, useSelectedBranches } from "./changes-data";
import { ChangesHead } from "./changes-head";
import { ChangesResult } from "./changes-result";
import { useDepth } from "./map-views";
import { useScreenParam } from "./screens";
import type { Retry } from "./state-view";

export function Changes({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const { selected } = useSelectedBranches();
  const [depth] = useDepth();
  const watch = useChanges(project, selected, depth, focusRetry);
  const data = watch.kind === "read" ? watch.data : undefined;

  return (
    <section className="changes" aria-labelledby="changes-title">
      <ChangesHead project={project} data={data} onRetry={onRetry} />
      {/* 解析は長くかかることがあるので、終わったことを支援技術に知らせる */}
      <output className="visually-hidden">
        {data?.state === "analyzed" && `影響する関数は ${data.counts.impacts.toLocaleString()} 件です`}
      </output>
      {(watch.kind === "loading" || watch.kind === "read") && <ChangedFiles project={project} data={data} />}
      <div className="changes-body">
        <ChangesBody watch={watch} onRetry={onRetry} focusRetry={focusRetry} result={ChangesResult} />
      </div>
    </section>
  );
}
