// 画面案 Fin-Diff の右側。左の差分は #87 で足す
import type { ChangesResponse } from "./api-types";
import { ChangeCounts } from "./changes-counts";
import { useChanges, useSelectedBranches } from "./changes-data";
import { failureText } from "./changes-failures";
import { ChangesHead } from "./changes-head";
import { ChangePlaces } from "./changes-places";
import { WarningIcon } from "./icons";
import { useDepth } from "./map-views";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

// 名前を並べるのは、この数まで
const shownNames = 3;

function namesOf(names: string[]) {
  const more = names.length > shownNames ? ` ほか ${names.length - shownNames}` : "";
  return `${names.slice(0, shownNames).join("、")}${more}`;
}

// NAV-06。結果が途中までのときに、その数をすべてと思わせない
function Notices({ data }: { data: ChangesResponse }) {
  const lacks = [
    { names: data.unread ?? [], what: "解析に入っていない Go のファイル", missed: "変更した関数" },
    { names: data.unreadable ?? [], what: "読めなかったパッケージ", missed: "影響" },
    { names: data.missing ?? [], what: "取得できなかった依存のパッケージ", missed: "影響" },
  ].filter(({ names }) => names.length > 0);

  if (!data.uncommitted && lacks.length === 0) {
    return null;
  }
  return (
    <ul className="changes-notices" aria-label="結果に入っていないもの">
      {data.uncommitted && (
        <li>
          <WarningIcon />
          <span>まだコミットしていない変更は、結果に入っていません。</span>
        </li>
      )}
      {lacks.map(({ names, what, missed }) => (
        <li key={what}>
          <WarningIcon />
          <span>
            {`${what}が ${names.length.toLocaleString()} 件あり、${missed}を見落としているかもしれません（${namesOf(names)}）。`}
          </span>
        </li>
      ))}
    </ul>
  );
}

function Result({ data }: { data: ChangesResponse }) {
  if (data.branch === data.base) {
    return (
      <StateView
        kind="empty"
        title={`確かめるブランチと比べる先が、どちらも ${data.base} です`}
        description="上のメニューから、変更を確かめるブランチを選んでください。"
      />
    );
  }
  if (data.counts.changed === 0) {
    return (
      <StateView
        kind="empty"
        title="変更した関数は 0 件です"
        description={`${data.base} から分かれた後のコミットに、Go の関数の変更がありません。テスト、型、変数だけの変更は数えません。`}
      />
    );
  }
  return (
    <>
      <ChangeCounts data={data} />
      <ChangePlaces data={data} />
    </>
  );
}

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
    return (
      <>
        <Notices data={data} />
        <Result data={data} />
      </>
    );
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
      <Body watch={watch} onRetry={onRetry} focusRetry={focusRetry} />
    </section>
  );
}
