import type { FileNode } from "./file-map-model";
import { WarningIcon } from "./icons";
import type { Box } from "./layout";
import { markOf, marks, placeOf } from "./map-model";
import { FullName, Name } from "./map-parts";

function splitPath(path: string) {
  const cut = path.lastIndexOf("/");
  return { name: path.slice(cut + 1), dir: path.slice(0, Math.max(cut, 0)) };
}

// MAP-07。テストは段に依らず、テストの色と「テスト」の文字で示す。選んだテストは、「選択中」に「テスト」の文字を足す。
// 使われる側は、段を持たない
function markOfNode(node: FileNode, colored: boolean) {
  const depth = node.depth < 0 || (node.test && node.depth > 0) ? undefined : node.depth;
  const mark = markOf(depth, colored);
  if (mark !== undefined) {
    return { mark, shown: node.test ? `${marks[mark].label} テスト` : marks[mark].label };
  }
  return { mark, shown: node.test ? "テスト" : undefined };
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
