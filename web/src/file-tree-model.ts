import type { FileItem } from "./api-types";

export type FolderNode = {
  kind: "folder";
  path: string;
  name: string;
  // その下のすべてのファイルの数
  files: number;
  // 自分のフォルダに直接あるファイルの数
  ownFiles: number;
  folders: FolderNode[];
  fileItems: FileNode[];
};

export type FileNode = { kind: "file"; path: string; name: string; test: boolean; functions: number };

export type Row = {
  node: FolderNode | FileNode;
  level: number;
  setSize: number;
  posInSet: number;
  expanded: boolean;
};

function newFolder(path: string, name: string): FolderNode {
  return { kind: "folder", path, name, files: 0, ownFiles: 0, folders: [], fileItems: [] };
}

function folderOf(root: FolderNode, parts: string[], byPath: Map<string, FolderNode>) {
  let folder = root;
  for (const [i, name] of parts.entries()) {
    const path = parts.slice(0, i + 1).join("/");
    let child = byPath.get(path);
    if (child === undefined) {
      child = newFolder(path, name);
      byPath.set(path, child);
      folder.folders.push(child);
    }
    folder = child;
  }
  return folder;
}

function byName(x: FolderNode, y: FolderNode) {
  return x.name < y.name ? -1 : 1;
}

// 数を数え、名前の順に並べる。画面案の cmd/api のように、ファイルが無く、フォルダを 1 つだけ持つフォルダは、子と 1 行にまとめる
function finish(folder: FolderNode): FolderNode {
  const folders = folder.folders.map((child) => finish(child)).toSorted(byName);
  const files = folder.ownFiles + folders.reduce((sum, child) => sum + child.files, 0);
  const [only] = folders;
  if (folder.ownFiles === 0 && folders.length === 1 && only !== undefined) {
    return { ...only, name: `${folder.name}/${only.name}` };
  }
  return { ...folder, folders, files };
}

// files は path の順に並んでいる。フォルダはフォルダの名前の順に、ファイルの前に並べる
export function buildTree(files: FileItem[]): FolderNode {
  const root = newFolder("", "");
  const byPath = new Map<string, FolderNode>();
  for (const file of files) {
    const parts = file.path.split("/");
    const name = parts.pop() ?? file.path;
    const folder = folderOf(root, parts, byPath);
    folder.ownFiles += 1;
    folder.fileItems.push({ kind: "file", path: file.path, name, test: file.test, functions: file.functions });
  }
  const folders = root.folders.map((child) => finish(child)).toSorted(byName);
  return { ...root, folders, files: files.length };
}

// 画面案のとおり、フォルダだけを持つ最上位のフォルダを開いておく
export function initiallyOpen(root: FolderNode) {
  return new Set(root.folders.filter((folder) => folder.ownFiles === 0).map((folder) => folder.path));
}

function matchesBelow(folder: FolderNode, query: string, memo: Map<FolderNode, boolean>): boolean {
  const known = memo.get(folder);
  if (known !== undefined) {
    return known;
  }
  const found = folder.folders.some(
    (child) => child.name.toLowerCase().includes(query) || matchesBelow(child, query, memo),
  );
  memo.set(folder, found);
  return found;
}

type Walk = { open: Set<string>; query: string; memo: Map<FolderNode, boolean>; rows: Row[] };

// query があるときは、一致したフォルダと、その親だけを出す。親は開いて出す。
// 一致したフォルダの中は、下に一致するフォルダがなければ絞らない
function walk(folder: FolderNode, level: number, filtering: boolean, w: Walk) {
  const folders = filtering
    ? folder.folders.filter(
        (child) => child.name.toLowerCase().includes(w.query) || matchesBelow(child, w.query, w.memo),
      )
    : folder.folders;
  const files = filtering ? [] : folder.fileItems;
  const setSize = folders.length + files.length;
  for (const [i, child] of folders.entries()) {
    const keepFiltering =
      filtering && (!child.name.toLowerCase().includes(w.query) || matchesBelow(child, w.query, w.memo));
    const expanded = keepFiltering || w.open.has(child.path);
    w.rows.push({ node: child, level, setSize, posInSet: i + 1, expanded });
    if (expanded) {
      walk(child, level + 1, keepFiltering, w);
    }
  }
  for (const [i, file] of files.entries()) {
    w.rows.push({ node: file, level, setSize, posInSet: folders.length + i + 1, expanded: false });
  }
}

export function visibleRows(root: FolderNode, open: Set<string>, query: string): Row[] {
  const w: Walk = { open, query: query.toLowerCase(), memo: new Map(), rows: [] };
  walk(root, 1, w.query !== "", w);
  return w.rows;
}
