// DIF-09。「変更の確認」の図に描く箱と線を、一覧と同じ答えから決める
import type { ChangedFunction, ChangePlace, ChangesResponse } from "./api-types";
import { entryOf } from "./call-labels";
import { howChanged } from "./diff-rows";
import { shortPlace } from "./function-map-model";
import type { MapEdge, MapNode } from "./map-fold";

// mark は、箱の上に出す文字で、fullMark は、省かずに書いたもの。place は、箱の中に出すファイルの場所で、一覧の関数では、同じ名前の箱があるときだけ出す。
// target は、一覧の関数。変更した関数では undefined
export type ChangeNode = MapNode & {
  name: string;
  mark: string;
  fullMark: string;
  place: string;
  details: string;
  target: ChangePlace | undefined;
};

type Changed = ChangedFunction & { file: string };

const idDigits = 6;

// 1 つの列では、id の順に出す。多い列でまとめられないよう、変更した関数では影響が広がるもの、一覧の関数では入口を受け付けるものを先に、
// その中では一覧と同じ順にする
function idOf(kind: string, isFirst: boolean, number: number) {
  return `${kind}${isFirst ? 0 : 1}-${String(number).padStart(idDigits, "0")}`;
}

// 別のファイルへ移した関数は、両方のファイルにあるので、移した先のものにする。
// テストの関数は除く。ただし、本体からテストへ移した関数は、変える前の本体から呼んでいれば、線の先に要る
function changedIn(data: ChangesResponse, called: Set<number>) {
  const found = new Map<number, Changed>();
  for (const { file, functions } of data.functions ?? []) {
    for (const fn of functions ?? []) {
      if ((!fn.test || called.has(fn.id)) && (fn.line !== undefined || !found.has(fn.id))) {
        found.set(fn.id, { ...fn, file });
      }
    }
  }
  return found;
}

function repeatedNames(names: string[]) {
  const seen = new Set<string>();
  return new Set(names.filter((name) => seen.size === seen.add(name).size));
}

function markOf(place: ChangePlace, entry: string | undefined) {
  return [place.before && "変える前", entry].filter(Boolean).join(" · ");
}

export function changeGraph(data: ChangesResponse) {
  const places = data.places ?? [];
  const called = new Set(places.filter(({ depth }) => depth === 1).flatMap(({ callees }) => callees ?? []));
  const changed = changedIn(data, called);
  const repeated = repeatedNames([...[...changed.values()].map(({ name }) => name), ...places.map(({ name }) => name)]);
  const changedId = (id: number) => idOf("changed", called.has(id), id);
  const placeId = (i: number) => idOf("place", (places[i]?.entries ?? []).length > 0, i);

  const nodes = [...changed].map(([id, fn]): ChangeNode => {
    const line = fn.line ?? fn.oldLine;
    const mark = howChanged(fn);
    return {
      id: changedId(id),
      test: false,
      column: 0,
      name: fn.name,
      mark,
      fullMark: mark,
      place: repeated.has(fn.name) ? `${shortPlace(fn)}:${line}` : shortPlace(fn),
      details: [fn.name, mark, `${fn.file}:${line}`].filter(Boolean).join(" "),
      target: undefined,
    };
  });
  for (const [i, place] of places.entries()) {
    const entry = entryOf({ entries: place.entries ?? [] }, data.entries ?? []);
    const at = `${place.file}:${place.line}`;
    nodes.push({
      id: placeId(i),
      test: false,
      column: -place.depth,
      name: place.name,
      mark: markOf(place, entry?.short),
      fullMark: markOf(place, entry?.all),
      place: repeated.has(place.name) ? `${shortPlace(place)}:${place.line}` : "",
      details: [place.fullName, entry?.all, at].filter(Boolean).join(" "),
      target: place,
    });
  }

  const edges = places.flatMap((place, i) =>
    (place.callees ?? []).map((callee): MapEdge => ({
      from: placeId(i),
      to: place.depth === 1 ? changedId(callee) : placeId(callee),
      kind: place.before ? "before" : "impact",
    })),
  );
  return { nodes, edges };
}
