import { useMemo } from "react";

import type { FunctionMapResponse, MapFunction } from "./api-types";
import { FoldedMap } from "./folded-map";
import { FunctionBox } from "./function-box";
import { functionGraph, idOf } from "./function-map-model";
import type { FunctionNode } from "./function-map-model";
import { useImpactView, useOpenColumns } from "./map-views";
import { useCodeWidth, usePaneClosed } from "./panes";
import { setScreenParams } from "./screens";

const sides = { users: "呼んでいる側", used: "呼ばれる側" };

// follow は、図の箱で選び直すことを知らせる
export function FunctionGraph({
  data,
  selected,
  follow,
}: {
  data: FunctionMapResponse;
  selected: MapFunction;
  follow: () => void;
}) {
  const graph = useMemo(() => functionGraph(data), [data]);
  const [impact] = useImpactView();
  const [open] = useOpenColumns();
  const treeClosed = usePaneClosed("tree");
  const codeClosed = usePaneClosed("code");
  const codeWidth = useCodeWidth();
  const colored = impact === "show";

  function select({ id, fn }: FunctionNode) {
    if (id !== idOf(selected)) {
      follow();
    }
    setScreenParams({ file: fn.file, function: fn.fullName, line: String(fn.line) });
  }

  return (
    <FoldedMap
      graph={graph}
      selected={idOf(selected)}
      colored={colored}
      line="呼んでいる"
      sides={sides}
      open={open}
      width={`${treeClosed} ${codeClosed} ${codeWidth}`}
      renderBox={(node, box) => <FunctionBox key={box.id} node={node} box={box} colored={colored} onSelect={select} />}
    />
  );
}
