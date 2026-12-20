// 「変更の確認」の、解析の結果
import type { ChangesResponse } from "./api-types";
import { ChangeCounts } from "./changes-counts";
import { ChangePlaces } from "./changes-places";
import { WarningIcon } from "./icons";
import { StateView } from "./state-view";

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

export function ChangesResult({ data }: { data: ChangesResponse }) {
  return (
    <>
      <Notices data={data} />
      <Result data={data} />
    </>
  );
}
