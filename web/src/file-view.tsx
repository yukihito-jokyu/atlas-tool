import type { FileMapResponse } from "./api-types";
import { FileGraph } from "./file-graph";
import { setScreenParams } from "./screens";

// follow は、図の箱で選び直すことを知らせる
export function FileView({ data, follow }: { data: FileMapResponse; follow: () => void }) {
  function select(file: string) {
    if (file !== data.selected) {
      follow();
    }
    // 前のファイルで選んでいた関数と行は、別のファイルに使わない
    setScreenParams({ file, function: "", line: "" });
  }

  return <FileGraph data={data} onSelect={select} />;
}
