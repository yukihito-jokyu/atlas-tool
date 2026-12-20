// DIF-08。確認する場所の一覧
import { useId, useState } from "react";

import type { ChangeEntry, ChangePlace, ChangesResponse } from "./api-types";
import { Badge } from "./call-badge";
import { nameOfEntry } from "./call-labels";
import { DepthMenu } from "./depth-menu";
import { WarningIcon } from "./icons";
import { Name } from "./map-parts";
import { cutOf } from "./map-views";
import { graphHref } from "./screens";
import { useWindow } from "./virtual-rows";

// changes.css の .changes-row と同じ高さ
const rowHeight = 60;
const overscan = 8;

// 画面案のとおり、入口の行では、呼ぶ関数の代わりに入口を出す。変える前の行は、呼んでいたことも書かないと、今の行に見える
function callText(before: boolean, callee: string, entry: string) {
  if (before) {
    return ` で ${callee} を呼んでいた`;
  }
  return entry === "" ? ` で ${callee} を呼ぶ` : "";
}

function namesOf(place: ChangePlace, entries: ChangeEntry[]) {
  return (place.entries ?? []).flatMap((i) => (entries[i] ? [nameOfEntry(entries[i])] : []));
}

function noteOf(place: ChangePlace, entries: ChangeEntry[]) {
  const calls = place.calls ?? [];
  const names = namesOf(place, entries);
  const moreCalls = calls.length > 1 ? ` ほか ${(calls.length - 1).toLocaleString()} 行` : "";
  const moreNames = names.length > 1 ? ` ほか ${names.length - 1}` : "";
  const entry = names.length === 0 ? "" : ` · 入口 ${names[0]}${moreNames}`;
  const { file, line, name } = calls[0] ?? { ...place, name: "" };
  return {
    at: `${place.before ? "変える前は " : ""}${file}:${line}`,
    rest: `${callText(place.before, name, entry)}${moreCalls}${entry}`,
  };
}

// 1 行に収まらずに省いたものも、すべて書く
function titleOf(place: ChangePlace, entries: ChangeEntry[]) {
  const calls = (place.calls ?? []).map(({ file, line, name }) => `${file}:${line} で ${name}`).join("、");
  const names = namesOf(place, entries).map((name) => `入口 ${name}`);
  return [place.fullName, ...names, calls].join(" ");
}

function Row({ place, entries, onFocus }: { place: ChangePlace; entries: ChangeEntry[]; onFocus: () => void }) {
  const { at, rest } = noteOf(place, entries);
  const title = titleOf(place, entries);
  const { file, fullName, line, name, depth, tested } = place;
  return (
    <>
      <span className="changes-text">
        <a
          href={graphHref({ unit: "function", file, function: fullName, line: String(line) })}
          title={title}
          onFocus={onFocus}
        >
          {name}
        </a>
        <span className="changes-note">
          <Name dir={at} />
          <span>{rest}</span>
        </span>
      </span>
      <Badge kind="step" text={`${depth} 段`} />
      {tested ? (
        <Badge kind="test" text="テストあり" />
      ) : (
        <span className="call-badge" data-kind="untested">
          <WarningIcon />
          テストなし
        </span>
      )}
    </>
  );
}

// 見えている行だけを描く（NFR-01）。行の中はふつうのリンクなので、Tab で移り、修飾キーで別のタブに開ける
function Rows({ places, entries }: { places: ChangePlace[]; entries: ChangeEntry[] }) {
  const { setElement, first, last, onScroll } = useWindow(places.length, rowHeight, overscan);
  const [focused, setFocused] = useState(0);

  // フォーカスしたことのある行は、範囲の外でも描く。消すと、フォーカスが失われて続きから移れない
  const shown = Array.from({ length: Math.max(0, last - first) }, (_, i) => first + i);
  if (focused < first) {
    shown.unshift(focused);
  } else if (focused >= last) {
    shown.push(focused);
  }

  return (
    <div ref={setElement} className="changes-scroll" onScroll={onScroll}>
      <ul style={{ height: places.length * rowHeight }}>
        {shown.map((i) => {
          const place = places[i];
          return (
            place && (
              <li
                key={i}
                className="changes-row"
                title={titleOf(place, entries)}
                aria-setsize={places.length}
                aria-posinset={i + 1}
                style={{ top: i * rowHeight }}
              >
                <Row place={place} entries={entries} onFocus={() => setFocused(i)} />
              </li>
            )
          );
        })}
      </ul>
    </div>
  );
}

export function ChangePlaces({ data }: { data: ChangesResponse }) {
  const heading = useId();
  const places = data.places ?? [];
  const cut = data.deeper > 0 && `${cutOf(data.depth)}。その先に ${data.deeper.toLocaleString()} 件`;

  return (
    <section className="place-list" aria-labelledby={heading}>
      <div className="place-head">
        <h2 id={heading}>確認する場所</h2>
        <p className="place-count">
          {places.length.toLocaleString()} 件{cut && ` · ${cut}`}
        </p>
        <span className="changes-depth">
          たどる深さ
          <DepthMenu />
        </span>
      </div>
      {places.some(({ before }) => before) && (
        <p className="place-none">
          「変える前は」の行は、変える前のコードで見つけた場所です。今は呼んでいないことがあります。
        </p>
      )}
      {!data.current && places.length > 0 && (
        <p className="place-none">
          名前から開く「つながり」は、作業中のフォルダを解析した結果です。{data.branch} のコードとは違うことがあります。
        </p>
      )}
      {places.length === 0 ? (
        <p className="place-none">変更した関数を呼んでいるほかの関数は、見つかりませんでした。</p>
      ) : (
        <Rows places={places} entries={data.entries ?? []} />
      )}
    </section>
  );
}
