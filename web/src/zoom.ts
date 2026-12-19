// MAP-15。図の倍率
import { useEffect, useEffectEvent, useState } from "react";
import type { KeyboardEvent, RefObject } from "react";
import { flushSync } from "react-dom";

import { moveMap } from "./pan";

// ボタンとキーで移る倍率
// oxlint-disable-next-line no-magic-numbers
const stops = [0.1, 0.15, 0.25, 0.35, 0.5, 0.75, 1, 1.25, 1.5, 2];
const zoomRange = { min: stops[0] ?? 1, max: stops.at(-1) ?? 1 };
// 「全体を表示」で 99.7% などになっても、次に押したときに、同じ % に見える倍率へ移らない
const slack = 0.005;
// ホイールの 1 目盛りと、指の細かい動きの、どちらでも 1 度に変えすぎない
const maxWheel = 25;
const wheelUnit = 100;
const half = 2;
// 全体を表示したときの、欄の上下のすき間
const margin = 16;
const keyStep = 60;

export type ZoomAction = "in" | "out" | "fit";
type Size = { width: number; height: number };
type Point = { x: number; y: number };
type Parts = Record<"card" | "area" | "canvas", RefObject<HTMLDivElement | null>>;
// room は、欄を画面に収めたときに、図に使える高さ
type View = { picture: string; zoom: number; room: number };

export function nextZoom(zoom: number, action: "in" | "out") {
  return action === "in"
    ? (stops.find((stop) => stop > zoom + slack) ?? zoom)
    : (stops.findLast((stop) => stop < zoom - slack) ?? zoom);
}

// 100% で画面に収まる図では、ボタンが動いて次に押す所がずれないよう、欄の高さを変えない。
// 収まらない図では、画面を送って読むので、図と一緒に伸ばす
function frameOf({ zoom, room }: View, { height }: Size) {
  if (zoom === 1) {
    return {};
  }
  return { minHeight: Math.min(height, room), maxHeight: zoom > 1 && height <= room ? height : undefined };
}

export function useZoom(parts: Parts, size: Size, picture: string) {
  const [view, setView] = useState<View>({ picture, zoom: 1, room: 0 });
  if (view.picture !== picture) {
    setView({ picture, zoom: 1, room: 0 });
  }

  // at は、倍率を変えても動かさない画面の点。なければ、図の見えている所の真ん中にする
  function zoomTo(zoomFor: (fit: number) => number, at?: Point) {
    const [card, area, canvas] = [parts.card.current, parts.area.current, parts.canvas.current];
    if (card === null || area === null || canvas === null) {
      return;
    }
    const windowHeight = document.documentElement.clientHeight;
    const room = Math.max(windowHeight - (card.offsetHeight - area.offsetHeight) - margin - margin, margin);
    const zoom = zoomFor(Math.min(1, area.clientWidth / size.width, room / size.height));
    const seen = area.getBoundingClientRect();
    const { x, y } = at ?? {
      x: seen.left + area.clientWidth / half,
      y: (Math.max(seen.top, 0) + Math.min(seen.bottom, windowHeight)) / half,
    };
    const before = canvas.getBoundingClientRect();
    flushSync(() => setView({ picture, zoom, room }));
    const after = canvas.getBoundingClientRect();
    const ratio = zoom / view.zoom;
    const shift = {
      x: after.left + (x - before.left) * ratio - x,
      y: after.top + (y - before.top) * ratio - y,
    };
    if (size.height > room) {
      moveMap(area, shift);
    } else {
      area.scrollBy(shift.x, shift.y);
    }
  }

  function act(action: ZoomAction) {
    if (action !== "fit") {
      zoomTo(() => nextZoom(view.zoom, action));
      return;
    }
    zoomTo((fit) => fit);
    const rect = parts.card.current?.getBoundingClientRect();
    if (rect && (rect.top < 0 || rect.bottom > document.documentElement.clientHeight)) {
      globalThis.scrollBy(0, rect.top - margin);
    }
  }

  const onWheel = useEffectEvent((event: WheelEvent) => {
    // トラックパッドを 2 本の指で広げる動きは、Ctrl を押したホイールとして届く
    if (!event.ctrlKey && !event.metaKey) {
      return;
    }
    event.preventDefault();
    const turned = Math.min(Math.max(event.deltaY, -maxWheel), maxWheel);
    // 「全体を表示」で下限より小さくなっていても、その倍率から動かす
    const min = Math.min(zoomRange.min, view.zoom);
    const zoom = Math.min(Math.max(view.zoom * Math.exp(-turned / wheelUnit), min), zoomRange.max);
    zoomTo(() => zoom, { x: event.clientX, y: event.clientY });
  });

  const { area } = parts;
  useEffect(() => {
    const target = area.current;
    const listener = (event: WheelEvent) => onWheel(event);
    // React の onWheel は、ブラウザの動きを止められない
    target?.addEventListener("wheel", listener, { passive: false });
    return () => target?.removeEventListener("wheel", listener);
  }, [area]);

  return { zoom: view.zoom, frame: frameOf(view, size), act };
}

const actions = new Map<string, ZoomAction>([
  ["+", "in"],
  // 米国配列で、Shift を押さずに + のキーを押したとき
  ["=", "in"],
  ["-", "out"],
  ["0", "fit"],
]);

const moves = new Map<string, Point>([
  ["ArrowLeft", { x: -keyStep, y: 0 }],
  ["ArrowRight", { x: keyStep, y: 0 }],
  ["ArrowUp", { x: 0, y: -keyStep }],
  ["ArrowDown", { x: 0, y: keyStep }],
]);

export function pressKey(event: KeyboardEvent, area: HTMLElement | null, act: (action: ZoomAction) => void) {
  // Ctrl や Cmd と + など、ブラウザの操作に残す
  if (event.altKey || event.ctrlKey || event.metaKey) {
    return;
  }
  const action = actions.get(event.key);
  const move = moves.get(event.key);
  if (action !== undefined) {
    event.preventDefault();
    act(action);
  } else if (move !== undefined && area !== null) {
    event.preventDefault();
    moveMap(area, move);
  }
}
