// MAP-15。図を動かす
import { useRef } from "react";
import type { MouseEvent, PointerEvent, RefObject } from "react";

// PointerEvent の buttons で、左のボタンか、触れている指を表すビット
export const primaryButton = 1;

// 押したときの小さなぶれは、動かしたことにしない
const threshold = 4;

// 欄の中で送れる分を送り、残りは画面を送る
export function moveMap(area: HTMLElement, { x, y }: { x: number; y: number }) {
  const before = area.scrollTop;
  area.scrollBy(x, y);
  globalThis.scrollBy(0, y - (area.scrollTop - before));
}

// マウスで図をつかんで動かす。指では、ブラウザの送りに任せる
export function usePan(area: RefObject<HTMLDivElement | null>) {
  const held = useRef<{ x: number; y: number; moving: boolean }>(null);
  // つかんで動かした後に届く click で、箱を押したことにしない
  const moved = useRef(false);

  function stop() {
    held.current = null;
  }

  function onPointerDown(event: PointerEvent) {
    moved.current = false;
    const { left, top } = event.currentTarget.getBoundingClientRect();
    const { clientWidth, clientHeight } = event.currentTarget;
    const onScrollbar = event.clientX >= left + clientWidth || event.clientY >= top + clientHeight;
    if (event.pointerType === "mouse" && !onScrollbar) {
      held.current = { x: event.clientX, y: event.clientY, moving: false };
    }
  }

  function onPointerMove(event: PointerEvent) {
    const from = held.current;
    if (from === null || area.current === null) {
      return;
    }
    // 右のボタンで押したときは動かさない。左のボタンも、ほかのボタンを押したまま離すと、pointerup は来ず、動きとして届く
    // oxlint-disable-next-line no-bitwise
    if ((event.buttons & primaryButton) === 0) {
      stop();
      return;
    }
    const move = { x: from.x - event.clientX, y: from.y - event.clientY };
    if (!from.moving && Math.hypot(move.x, move.y) < threshold) {
      return;
    }
    if (!from.moving) {
      // 押したときに捕まえると、動かさずに離したときの click が、箱に届かない
      event.currentTarget.setPointerCapture(event.pointerId);
      moved.current = true;
    }
    held.current = { x: event.clientX, y: event.clientY, moving: true };
    moveMap(area.current, move);
  }

  function onPointerLeave() {
    // 動かし始めるまでは捕まえていないので、外で離しても届かない
    if (held.current?.moving === false) {
      stop();
    }
  }

  function onClickCapture(event: MouseEvent) {
    // 取り消されると click が届かず、印が残る。キーで押した click（detail が 0）は、つかんだ後のものではない
    if (moved.current && event.detail > 0) {
      moved.current = false;
      event.stopPropagation();
      // リンクの箱は、届かなくても開く
      event.preventDefault();
    }
  }

  return {
    onPointerDown,
    onPointerMove,
    onPointerLeave,
    onPointerUp: stop,
    onPointerCancel: stop,
    onLostPointerCapture: stop,
    onClickCapture,
  };
}
