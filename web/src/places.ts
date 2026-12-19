// 「直したら見る場所」（MAP-10）の行を、図と同じ答えから作る
import type { FileMapResponse, FunctionMapResponse, MapFunction } from "./api-types";
import { stepText } from "./call-labels";
import { idOf } from "./function-map-model";

// target は、行を押すと選ぶもの。name と note は行に出す文字で、detail は省かずに書いた note
export type Place<T> = {
  target: T;
  id: string;
  name: string;
  note: string;
  fullName: string;
  detail: string;
  test: boolean;
  depth: number;
};

// テストは影響の後に読むので、後ろにまとめる。それぞれの中では、答えの段の順のままにする
function testsLast<T>(places: Array<Place<T>>) {
  return [...places.filter(({ test }) => !test), ...places.filter(({ test }) => test)];
}

// from の関数から、1 段手前の関数を呼ぶ行を集める
function linesTowardSelected({ functions, calls }: FunctionMapResponse) {
  const depths = (functions ?? []).map(({ depth }) => depth);
  const found = new Map<number, number[]>();
  for (const { from, to, lines } of calls ?? []) {
    if (depths[to] === Number(depths[from]) - 1) {
      found.set(from, (found.get(from) ?? []).concat(lines ?? []));
    }
  }
  return found;
}

export function functionPlaces(data: FunctionMapResponse) {
  const linesOf = linesTowardSelected(data);
  return testsLast(
    (data.functions ?? []).flatMap((fn, i): Array<Place<MapFunction>> => {
      if (fn.depth <= 0) {
        return [];
      }
      const lines = [...new Set(linesOf.get(i))].toSorted((a, b) => a - b);
      const more = lines.length > 1 ? ` ほか ${lines.length - 1} 行` : "";
      return [
        {
          target: fn,
          id: idOf(fn),
          name: fn.name,
          note: `${fn.file}:${lines[0] ?? fn.line}${more}`,
          fullName: fn.fullName,
          detail: `${fn.file}:${lines.join("、")}`,
          test: fn.test,
          depth: fn.depth,
        },
      ];
    }),
  );
}

export function filePlaces({ users }: FileMapResponse) {
  return testsLast(
    (users ?? []).map(({ path, functions, test, depth }): Place<string> => {
      const names = functions ?? [];
      const more = names.length > 1 ? ` ほか ${names.length - 1}` : "";
      const note = `${names[0] ?? ""}${more}`;
      return { target: path, id: path, name: path, note, fullName: path, detail: names.join("、"), test, depth };
    }),
  );
}

export function countText(places: Array<Place<unknown>>) {
  const tests = places.filter(({ test }) => test).length;
  return `${(places.length - tests).toLocaleString()} 件 · テスト ${tests.toLocaleString()} 件`;
}

export function stepOfPlace({ test, depth }: Place<unknown>) {
  return { kind: depth === 1 && !test ? "direct" : "indirect", text: stepText(depth) };
}

// FUN-05。受け取った人は、画面のように行を指して残りを確かめられないので、省いた行も書く
export function functionPlacesText({ name, file, line }: MapFunction, places: Array<Place<unknown>>, cut?: string) {
  const rows = places.map((place) => {
    const parts = [place.name, place.detail, place.test && "テスト", stepOfPlace(place).text];
    return `- ${parts.filter(Boolean).join(" · ")}`;
  });
  const count = [countText(places), cut].filter(Boolean).join(" · ");
  return [`${name}（${file}:${line}）を直したら見る場所`, count, "", ...rows].join("\n");
}
