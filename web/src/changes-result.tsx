// 「変更の確認」の、解析の結果
import type { ChangesResponse } from "./api-types";
import { ChangeCounts } from "./changes-counts";
import { ChangePlaces } from "./changes-places";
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
  const lacks = [
    ...lackText(data.unread, "解析に入っていない Go のファイル", "変更した関数"),
    ...unreadableNotices(data),
    ...lackText(data.missing, "取得できなかった依存のパッケージ", "影響"),
  ];
  if (data.uncommitted) {
    lacks.unshift("まだコミットしていない変更は、結果に入っていません。");
  }
  if (lacks.length === 0) {
    return null;
  }
  return (
    <ul className="changes-notices" aria-label="結果に入っていないもの">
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
    return <StateView kind="empty" {...unchangedText(data)} />;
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
