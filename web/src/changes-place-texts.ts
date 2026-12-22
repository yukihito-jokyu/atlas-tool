// DIF-08、DIF-10。確認する場所の文
import type { ChangeEntry, ChangePlace, ChangesResponse } from "./api-types";
import { nameOfEntry } from "./call-labels";

export function namesOf(place: ChangePlace, entries: ChangeEntry[]) {
  return (place.entries ?? []).flatMap((i) => (entries[i] ? [nameOfEntry(entries[i])] : []));
}

function comparedText({ worktree, branch, base }: ChangesResponse) {
  if (worktree) {
    return `${branch === "" ? "" : `${branch} の`}作業中の変更`;
  }
  return `${branch} → ${base}`;
}

export function markedText(marked: number, count: number) {
  return `確認した ${marked.toLocaleString()} / ${count.toLocaleString()} 件`;
}

// 一覧を写す文。形は「直したら見る場所」を写す文（FUN-05）にそろえる。
// 受け取った人は、画面のように行を指して残りを確かめられないので、省いた行と入口も書く
// 印を読めなければ、画面と同じく、印を書かずに件数だけにする
export function changePlacesText(data: ChangesResponse, marked: ReadonlySet<string> | undefined, cut: string | false) {
  const places = data.places ?? [];
  const entries = data.entries ?? [];
  const rows = places.map((place) => {
    const calls = (place.calls ?? [])
      .map(({ file, line, name }) =>
        place.before ? `変える前は ${file}:${line} で ${name} を呼んでいた` : `${file}:${line} で ${name} を呼ぶ`,
      )
      .join("、");
    const parts = [
      place.name,
      calls,
      ...namesOf(place, entries).map((name) => `入口 ${name}`),
      `${place.depth} 段`,
      place.tested ? "テストあり" : "テストなし",
      marked?.has(place.fullName) && "確認した",
    ];
    return `- ${parts.filter(Boolean).join(" · ")}`;
  });
  const done = marked && markedText(places.filter(({ fullName }) => marked.has(fullName)).length, places.length);
  const head = [done ?? `${places.length.toLocaleString()} 件`, cut].filter(Boolean).join(" · ");
  return [`確認する場所（${comparedText(data)}）`, head, "", ...rows].join("\n");
}
