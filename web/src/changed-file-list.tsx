// DIF-04。変更したファイルの一覧
import { useMemo, useState } from "react";

import type { ChangedFileItem } from "./api-types";
import { FileIcon } from "./icons";
import { Name } from "./map-parts";
import { VirtualTree } from "./virtual-tree";

const rowHeight = 36;

const statusTexts: Record<string, string> = {
  added: "追加",
  deleted: "削除",
  renamed: "名前の変更",
  type: "種類の変更",
};

function badgesOf({ status, submodule, binary }: ChangedFileItem) {
  return [statusTexts[status], submodule && "サブモジュール", binary && "文字でない"].filter(
    (text) => typeof text === "string",
  );
}

function FileRow({ file }: { file: ChangedFileItem }) {
  return (
    <>
      <FileIcon />
      <span className="changed-path">
        <Name dir={file.path} />
      </span>
      {badgesOf(file).map((text) => (
        <span key={text} className="changed-badge">
          {text}
        </span>
      ))}
      {!file.binary && (
        <span className="changed-size">
          <span data-kind="added">+{file.added.toLocaleString()}</span>
          <span data-kind="deleted">−{file.deleted.toLocaleString()}</span>
        </span>
      )}
    </>
  );
}

function labelOf(file: ChangedFileItem) {
  const size = file.binary ? [] : [`${file.added} 行を足し、${file.deleted} 行を消した`];
  return [file.path, ...badgesOf(file), ...size].join(" ");
}

export function ChangedFileList({
  files,
  selected,
  onSelect,
}: {
  files: ChangedFileItem[];
  selected: string;
  onSelect: (path: string) => void;
}) {
  const rows = useMemo(
    () => files.map((file, i) => ({ file, level: 1, setSize: files.length, posInSet: i + 1, expanded: undefined })),
    [files],
  );
  // 「戻る」などで選んだファイルが変わったら、キーボードで動く行もそこへ移す
  const [moved, setMoved] = useState({ selected, path: selected });
  if (moved.selected !== selected) {
    setMoved({ selected, path: selected });
  }
  const select = ({ file }: { file: ChangedFileItem }) => onSelect(file.path);

  return (
    <VirtualTree
      label="変更したファイル"
      rows={rows}
      rowHeight={rowHeight}
      found={files.findIndex(({ path }) => path === moved.path)}
      onMove={({ file }) => setMoved({ selected, path: file.path })}
      onEnter={select}
      onPress={select}
      renderRow={({ file }, props) => (
        <div
          key={file.path}
          {...props}
          className="tree-row changed-row"
          aria-label={labelOf(file)}
          aria-current={file.path === selected || undefined}
          title={file.oldPath === "" ? file.path : `${file.oldPath} → ${file.path}`}
          style={{ top: props["data-index"] * rowHeight }}
        >
          <FileRow file={file} />
        </div>
      )}
    />
  );
}
