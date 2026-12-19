import type { FileNode } from "./file-map-model";
import { WarningIcon } from "./icons";
import type { Box } from "./layout";
import { markOfNode, placeOf } from "./map-model";
import { FullName, Name } from "./map-parts";

function splitPath(path: string) {
  const cut = path.lastIndexOf("/");
  return { name: path.slice(cut + 1), dir: path.slice(0, Math.max(cut, 0)) };
}

export function FileBox({
  node,
  box,
  colored,
  onSelect,
}: {
  node: FileNode;
  box: Box;
  colored: boolean;
  onSelect: (path: string) => void;
}) {
  const { name, dir } = splitPath(node.id);
  const { mark, shown } = markOfNode(node, colored);

  return (
    <button
      type="button"
      className="map-box map-file-box"
      data-path={node.id}
      data-mark={mark}
      data-test={node.test ? "" : undefined}
      aria-pressed={mark === "selected"}
      aria-label={[shown, name, dir].filter(Boolean).join(" ")}
      style={placeOf(box)}
      onClick={() => onSelect(node.id)}
    >
      {shown !== undefined && (
        <span className="map-mark">
          {mark === "direct" && <WarningIcon />}
          {shown}
        </span>
      )}
      <b className="map-file">{name}</b>
      {dir !== "" && (
        <span className="map-size">
          <Name dir={dir} />
        </span>
      )}
      <FullName text={node.id} />
    </button>
  );
}
