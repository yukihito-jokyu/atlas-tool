// FUN-04。選んだ関数から届く入口
import { useState } from "react";

import type { ReachedEntry } from "./api-types";
import { nameOfEntry } from "./call-labels";
import type { EntryName } from "./call-labels";
import { entryHref } from "./entry-model";
import { WarningIcon } from "./icons";
import { useScreenParam } from "./screens";

const first = 5;

// 4.3。名前から「入口から見る」へ移る。変える前のコードにだけある登録は、今の解析の結果にないので、移らない
export function EntryNames({ entries }: { entries: EntryName[] }) {
  const [project] = useScreenParam("project", "", () => true);
  const [all, setAll] = useState(false);
  // 1 つだけ残る分は、まとめても場所が減らないので出す
  const shown = all || entries.length <= first + 1 ? entries : entries.slice(0, first);
  return (
    <>
      <ul>
        {shown.map((entry, i) => (
          // 同じ場所で、同じパスを 2 度登録できるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <li key={i} title={`${entry.file}:${entry.line}`}>
            {entry.before ? nameOfEntry(entry) : <a href={entryHref(project, entry)}>{nameOfEntry(entry)}</a>}
          </li>
        ))}
      </ul>
      {shown.length < entries.length && (
        <button type="button" onClick={() => setAll(true)}>
          ほか {entries.length - shown.length} 件を出す
        </button>
      )}
    </>
  );
}

export function ReachedEntries({ entries }: { entries: ReachedEntry[] }) {
  if (entries.length === 0) {
    return (
      <p className="reached-none">
        届く入口は見つかりません。呼んでいる側をすべてたどっても、読み取れた入口に着きませんでした。
      </p>
    );
  }
  return (
    <section className="reached-entries" aria-label="届く入口">
      <WarningIcon />
      <h2>届く入口 {entries.length}</h2>
      <EntryNames entries={entries} />
    </section>
  );
}
