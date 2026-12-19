import { useMemo } from "react";

import type { FunctionMapResponse, MapFunction } from "./api-types";
import { FoldedMap } from "./folded-map";
import { FunctionBox } from "./function-box";
import { functionGraph, idOf } from "./function-map-model";
import { useImpactView, useOpenColumns } from "./map-views";
import { useCodeWidth, usePaneClosed } from "./panes";

const sides = { users: "呼んでいる側", used: "呼ばれる側" };

export function FunctionGraph({
  data,
  selected,
  onSelect,
}: {
  data: FunctionMapResponse;
  selected: MapFunction;
  onSelect: (fn: MapFunction) => void;
}) {
  const graph = useMemo(() => functionGraph(data), [data]);
  const [impact] = useImpactView();
  const [open] = useOpenColumns();
  const treeClosed = usePaneClosed("tree");
  const codeClosed = usePaneClosed("code");
  const codeWidth = useCodeWidth();
  const colored = impact === "show";

  return (
    <FoldedMap
      graph={graph}
      selected={idOf(selected)}
      colored={colored}
      line="呼んでいる"
      sides={sides}
      open={open}
      width={`${treeClosed} ${codeClosed} ${codeWidth}`}
      renderBox={(node, box) => (
        <FunctionBox key={box.id} node={node} box={box} colored={colored} onSelect={({ fn }) => onSelect(fn)} />
      )}
    />
  );
}
