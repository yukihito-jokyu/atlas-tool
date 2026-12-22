// 「変更の確認」の、解析の結果
import type { ChangesResponse } from "./api-types";
import { ChangeCounts } from "./changes-counts";
import { useSelectedBranches } from "./changes-data";
import { ChangePlaces } from "./changes-places";
import { ChangeTests } from "./changes-tests";
import { unchangedText } from "./changes-unchanged";
import { namesOf, unreadableNotices } from "./changes-unreadable";
import { WarningIcon } from "./icons";
import { StateView } from "./state-view";

function lackText(names: string[] | null, what: string, missed: string) {
  if (names === null || names.length === 0) {
    return [];
  }
  return [
    `${what}が ${names.length.toLocaleString()} 件あり、${missed}を見落としているかもしれません（${namesOf(names)}）。`,
  ];
}

// NAV-06。結果が途中までのときに、その数をすべてと思わせない
function Notices({ data }: { data: ChangesResponse }) {
  const { setWorktree } = useSelectedBranches();
  const lacks = [
    ...lackText(data.unread, "解析に入っていない Go のファイル", "変更した関数"),
    ...unreadableNotices(data),
    ...lackText(data.missing, "取得できなかった依存のパッケージ", "影響"),
  ];
  if (lacks.length === 0 && !data.uncommitted) {
    return null;
  }
  return (
    <ul className="changes-notices" aria-label="結果に入っていないもの">
      {data.uncommitted && (
        <li>
          <WarningIcon />
          <span>
            まだコミットしていない変更は、結果に入っていません。
            <button
              type="button"
              onClick={() => {
                // このボタンは消えるので、メニューから選んだときと同じ所へ、先にフォーカスを移す
                document.querySelector<HTMLElement>(".branch-button")?.focus();
                setWorktree();
              }}
            >
              作業中の変更を確かめる
            </button>
          </span>
        </li>
      )}
      {lacks.map((text) => (
        <li key={text}>
          <WarningIcon />
          <span>{text}</span>
        </li>
      ))}
    </ul>
  );
}

function Result({ data }: { data: ChangesResponse }) {
  if (data.counts.changed === 0) {
    return (
      <>
        <StateView kind="empty" {...unchangedText(data)} />
        {/* テストの関数だけを変えたときも、変えたテストは流せる。消しただけなら、流すテストがないことを出す */}
        {(data.functions?.length ?? 0) > 0 && <ChangeTests data={data} />}
      </>
    );
  }
  return (
    <>
      <ChangeCounts data={data} />
      <ChangePlaces data={data} />
      <ChangeTests data={data} />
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
