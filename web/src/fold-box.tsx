// MAP-06。まとめた「ほか N」の箱と、開いた分をたたむ箱
import type { CSSProperties } from "react";

import type { Press } from "./folding";
import type { More } from "./map-fold";

function testsOf({ hidden, tests }: More) {
  if (tests === 0) {
    return "";
  }
  return tests === hidden ? "すべてテスト" : `うちテスト ${tests.toLocaleString()}`;
}

// side は、どの列の箱かを、支援技術に伝える。first は、たたんだときに残る数
export function FoldBox({
  side,
  foldKey,
  more,
  first,
  style,
  onPress,
}: {
  side: string;
  foldKey: string;
  more: More | undefined;
  first: number;
  style?: CSSProperties;
  onPress: Press;
}) {
  const tests = more === undefined ? "" : testsOf(more);
  const name = more === undefined ? "たたむ" : `ほか ${more.hidden.toLocaleString()}`;
  const opens = more?.next.length === more?.hidden ? "押すと開く" : `押すと ${more?.next.length} ずつ開く`;
  const note = more === undefined ? `初めの ${first} に戻す` : opens;

  return (
    <button
      type="button"
      className="map-fold"
      data-fold={foldKey}
      aria-label={[side, name, note, tests].filter(Boolean).join(" ")}
      style={style}
      onClick={(event) => onPress(foldKey, more, event.currentTarget)}
    >
      {tests !== "" && <span className="map-mark">{tests}</span>}
      <b>{name}</b>
      <span className="map-size">{note}</span>
    </button>
  );
}
