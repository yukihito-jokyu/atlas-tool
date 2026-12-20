// つながりの図で、ディレクトリとファイルの単位が共有する値（MAP-07）
import type { CSSProperties } from "react";

import type { Box } from "./layout";

export const spacing = { width: 136, height: 56, gapX: 48, gapY: 40 };
// 上は、いちばん上の箱の上に出す「選択中」などの文字の分を空ける
export const padding = { top: 32, left: 16, right: 16, bottom: 16 };

export type Mark = "selected" | "direct" | "indirect";

export const marks: Record<Mark, { label: string; legend: string }> = {
  selected: { label: "選択中", legend: "選択中" },
  direct: { label: "要確認", legend: "直接に影響" },
  indirect: { label: "間接に影響", legend: "間接に影響" },
};

// MAP-08。影響の色を消したときは、選んでいることだけを示す
export function markOf(depth: number | undefined, colored: boolean): Mark | undefined {
  if (depth === undefined || (depth > 0 && !colored)) {
    return undefined;
  }
  if (depth === 0) {
    return "selected";
  }
  return depth === 1 ? "direct" : "indirect";
}

// MAP-07。テストは段に依らず、テストの色と「テスト」の文字で示す。選んだテストは、「選択中」に「テスト」の文字を足す。
// 使われる側は、段を持たない
export function markOfNode(node: { depth: number; test: boolean }, colored: boolean) {
  const depth = node.depth < 0 || (node.test && node.depth > 0) ? undefined : node.depth;
  const mark = markOf(depth, colored);
  if (mark !== undefined) {
    return { mark, shown: node.test ? `${marks[mark].label} テスト` : marks[mark].label };
  }
  return { mark, shown: node.test ? "テスト" : undefined };
}

// before は、変える前のコードにある呼び出し（DIF-09）
export type Kind = "plain" | "impact" | "test" | "before";

export function placeOf(box: Box): CSSProperties {
  return { left: box.x + padding.left, top: box.y + padding.top, width: box.width, height: box.height };
}
