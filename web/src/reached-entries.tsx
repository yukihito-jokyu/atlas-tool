// FUN-04。選んだ関数から届く入口
import { useState } from "react";

import type { ReachedEntry } from "./api-types";
import { WarningIcon } from "./icons";

const first = 5;

// パスを読み取れない入口は、登録を書いた場所で示す
function nameOf({ method, path, file, line }: ReachedEntry) {
  return [method, path === "" ? `${file}:${line}` : path].filter(Boolean).join(" ");
}

export function ReachedEntries({ entries }: { entries: ReachedEntry[] }) {
  const [all, setAll] = useState(false);

  if (entries.length === 0) {
    return (
      <p className="reached-none">
        届く入口は見つかりません。呼んでいる側をすべてたどっても、読み取れた入口に着きませんでした。
      </p>
    );
  }
  // 1 つだけ残る分は、まとめても場所が減らないので出す
  const shown = all || entries.length <= first + 1 ? entries : entries.slice(0, first);
  return (
    <section className="reached-entries" aria-label="届く入口">
      <WarningIcon />
      <h2>届く入口 {entries.length}</h2>
      <ul>
        {shown.map((entry, i) => (
          // 同じ場所で、同じパスを 2 度登録できるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <li key={i} title={`${entry.file}:${entry.line}`}>
            {nameOf(entry)}
          </li>
        ))}
      </ul>
      {shown.length < entries.length && (
        <button type="button" onClick={() => setAll(true)}>
          ほか {entries.length - shown.length} 件を出す
        </button>
      )}
    </section>
  );
}
