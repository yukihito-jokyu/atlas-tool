import { useMemo } from "react";

import type { FileMapResponse } from "./api-types";
import { FileBox } from "./file-box";
import { fileGraph } from "./file-map-model";
import { FoldedMap } from "./folded-map";
import { useImpactView, useOpenColumns } from "./map-views";
import { useCodeWidth, usePaneClosed } from "./panes";
import { setScreenParams } from "./screens";

// follow は、図の箱で選び直すことを知らせる
export function FileGraph({ data, follow }: { data: FileMapResponse; follow: () => void }) {
  const graph = useMemo(() => fileGraph(data), [data]);
  const [impact] = useImpactView();
  const [open] = useOpenColumns();
  const treeClosed = usePaneClosed("tree");
  const codeClosed = usePaneClosed("code");
  const codeWidth = useCodeWidth();
  const colored = impact === "show";

  function select(file: string) {
    if (file !== data.selected) {
      follow();
    }
    // 前のファイルで選んでいた関数と行は、別のファイルに使わない
    setScreenParams({ file, function: "", line: "" });
  }

  return (
    <FoldedMap
      graph={graph}
      selected={data.selected}
      colored={colored}
      line="使っている"
      open={open}
      width={`${treeClosed} ${codeClosed} ${codeWidth}`}
      renderBox={(node, box) => <FileBox key={box.id} node={node} box={box} colored={colored} onSelect={select} />}
    />
  );
}
