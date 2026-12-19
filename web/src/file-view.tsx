// ファイルの単位の、図と、その下に出すもの
import { useMemo } from "react";

import type { FileMapResponse } from "./api-types";
import { FileGraph } from "./file-graph";
import { PlaceList } from "./place-list";
import { filePlaces } from "./places";
import { setScreenParams } from "./screens";

// follow は、図か一覧で選び直すことを知らせる
export function FileView({ data, follow }: { data: FileMapResponse; follow: () => void }) {
  const places = useMemo(() => filePlaces(data), [data]);
  const name = data.selected.slice(data.selected.lastIndexOf("/") + 1);

  function select(file: string) {
    if (file !== data.selected) {
      follow();
    }
    // 前のファイルで選んでいた関数と行は、別のファイルに使わない
    setScreenParams({ file, function: "", line: "" });
  }

  return (
    <div className="map-stack">
      <FileGraph data={data} onSelect={select} />
      <PlaceList
        name={name}
        places={places}
        none={`見る場所は見つかりませんでした。${name} の関数を呼んでいるファイルが、このリポジトリの中に見つからないためです。型や定数だけを使うファイルは、ここには出ません。`}
        onSelect={select}
      />
    </div>
  );
}
