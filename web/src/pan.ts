// MAP-15。図を動かす

// 欄の中で送れる分を送り、残りは画面を送る
export function moveMap(area: HTMLElement, { x, y }: { x: number; y: number }) {
  const before = area.scrollTop;
  area.scrollBy(x, y);
  globalThis.scrollBy(0, y - (area.scrollTop - before));
}
