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

export type Kind = "plain" | "impact" | "test";

export function placeOf(box: Box): CSSProperties {
  return { left: box.x + padding.left, top: box.y + padding.top, width: box.width, height: box.height };
}
