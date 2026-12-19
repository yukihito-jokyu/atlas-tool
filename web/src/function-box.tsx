import type { FunctionNode } from "./function-map-model";
import { WarningIcon } from "./icons";
import type { Box } from "./layout";
import { markOfNode, placeOf } from "./map-model";
import { FullName, Name } from "./map-parts";

export function FunctionBox({
  node,
  box,
  colored,
  onSelect,
}: {
  node: FunctionNode;
  box: Box;
  colored: boolean;
  onSelect: (node: FunctionNode) => void;
}) {
  const { fn, id, place, test } = node;
  const { mark, shown } = markOfNode(node, colored);
  const where = `${fn.file}:${fn.line}`;

  return (
    <button
      type="button"
      className="map-box map-file-box"
      data-path={id}
      data-mark={mark}
      data-test={test ? "" : undefined}
      aria-pressed={mark === "selected"}
      aria-label={[shown, fn.name, where].filter(Boolean).join(" ")}
      style={placeOf(box)}
      onClick={() => onSelect(node)}
    >
      {shown !== undefined && (
        <span className="map-mark">
          {mark === "direct" && <WarningIcon />}
          {shown}
        </span>
      )}
      <Name dir={fn.name} separator="." />
      <span className="map-size">
        <Name dir={place} />
      </span>
      <FullName text={`${fn.fullName} ${where}`} />
    </button>
  );
}
