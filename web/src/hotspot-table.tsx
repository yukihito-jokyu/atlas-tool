// 画面案 Fin-Hotspot の注意度の表
import { useEffect, useRef, useState } from "react";

import type { HotspotItem } from "./api-types";
import { Badge } from "./call-badge";
import { WarningIcon } from "./icons";

// HOT-06。先に出す件数と、「続きを見る」で足す件数
const pageSize = 20;

// HOT-07。「使っているファイル 4 × 変更 9回 × テストなし 1.5」
function calculationOf({ users, changes, tested }: HotspotItem) {
  const terms = [`使っているファイル ${users.toLocaleString()}`, `変更 ${changes.toLocaleString()}回`];
  return (tested ? terms : [...terms, "テストなし 1.5"]).join(" × ");
}

function TestBadge({ tested }: { tested: boolean }) {
  return tested ? (
    <Badge kind="test" text="あり" />
  ) : (
    <span className="call-badge" data-kind="untested">
      <WarningIcon />
      なし
    </span>
  );
}

// 順は、絞り込む前の並びでの順（HOT-05）
export type RankedHotspot = { hotspot: HotspotItem; rank: number };

type TableProps = {
  hotspots: RankedHotspot[];
  selected: string;
  onSelect: (path: string) => void;
  // 絞り込んで 0 件になると表を外すので、出す件数は表の外で持つ。上位 20 件より少ない値は 20 件とする
  count: number;
  setCount: (count: number) => void;
};

// 選んだファイルが上位 20 件の外でも、開き直したときと「戻る」で、その行まで出す
export function HotspotTable({ hotspots, selected, onSelect, count: kept, setCount }: TableProps) {
  const count = Math.max(kept, pageSize);
  const [focusAt, setFocusAt] = useState(-1);
  // 履歴の「戻る」「進む」で並べ方が変わっても、フォーカスを置いた行を消さない
  const [focused, setFocused] = useState("");
  const body = useRef<HTMLTableSectionElement>(null);
  const index = Math.max(
    ...[selected, focused].map((file) => hotspots.findIndex(({ hotspot }) => hotspot.path === file)),
  );
  const needed = Math.ceil((index + 1) / pageSize) * pageSize;
  // 一度出した行は、選び直しても履歴を行き来しても減らさない。減らすと、行に置いたフォーカスが消える
  useEffect(() => {
    if (needed > count) {
      setCount(needed);
    }
  }, [needed, count, setCount]);
  const shown = Math.min(hotspots.length, Math.max(count, needed));

  // 押したボタンは、続きを出し切ると消えるので、足した最初の行へフォーカスを移す
  useEffect(() => {
    if (focusAt >= 0) {
      body.current?.querySelectorAll("button")[focusAt]?.focus();
    }
  }, [focusAt]);

  return (
    <div className="hotspot-table">
      <table>
        <thead>
          <tr>
            <th scope="col">順</th>
            <th scope="col">ファイル</th>
            <th scope="col">テスト</th>
            <th scope="col">注意度</th>
          </tr>
        </thead>
        <tbody ref={body}>
          {hotspots.slice(0, shown).map(({ hotspot, rank }) => (
            <tr
              key={hotspot.path}
              data-selected={hotspot.path === selected || undefined}
              // 行のどこを押しても選ぶ。キーボードでは、行の中のボタンで選ぶ
              onClick={() => onSelect(hotspot.path)}
            >
              <td className="hotspot-rank">{rank}</td>
              <td className="hotspot-file">
                <button
                  type="button"
                  aria-current={hotspot.path === selected || undefined}
                  onFocus={() => setFocused(hotspot.path)}
                  onBlur={() => setFocused("")}
                >
                  {hotspot.path}
                </button>
                <span className="hotspot-calc">{calculationOf(hotspot)}</span>
              </td>
              <td>
                <TestBadge tested={hotspot.tested} />
              </td>
              <td className="hotspot-score">{Number(hotspot.score).toLocaleString()}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="hotspot-more">
        {hotspots.length.toLocaleString()}ファイル中 {shown.toLocaleString()}件
        {shown < hotspots.length && (
          <button
            type="button"
            onClick={() => {
              setCount(shown + pageSize);
              setFocusAt(shown);
            }}
          >
            続きを見る
          </button>
        )}
      </div>
    </div>
  );
}
