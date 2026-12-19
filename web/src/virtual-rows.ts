import { useCallback, useEffect, useRef, useState } from "react";

// 高さの決まった行のうち、見えている行と前後の overscan 行の範囲を返す（NFR-01）。first から last の手前までを描く
export function useWindow(count: number, rowHeight: number, overscan: number) {
  const [element, setElement] = useState<HTMLDivElement | null>(null);
  const [view, setView] = useState({ top: 0, height: 0 });

  useEffect(() => {
    if (element === null) {
      return;
    }
    const observer = new ResizeObserver(() => setView({ top: element.scrollTop, height: element.clientHeight }));
    observer.observe(element);
    return () => observer.disconnect();
  }, [element]);

  const first = Math.max(0, Math.floor(view.top / rowHeight) - overscan);
  const last = Math.min(count, Math.ceil((view.top + view.height) / rowHeight) + overscan);
  const onScroll = () => {
    if (element !== null) {
      setView({ top: element.scrollTop, height: element.clientHeight });
    }
  };
  return { element, setElement, first, last, onScroll, visible: view.height > 0 };
}

// place が変わるたびに 1 度、欄を送る。閉じて隠した欄は送れないので、開いて visible になったときに送る。
// 今の place で送り終えたかを確かめる関数を返す
export function usePlacement(element: HTMLElement | null, visible: boolean, place: () => void) {
  const placed = useRef<() => void>(null);

  useEffect(() => {
    if (element !== null && element.clientHeight > 0 && placed.current !== place) {
      placed.current = place;
      place();
    }
    // visible は使わないが、閉じた欄を開いたときに確かめ直すために入れる
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [element, visible, place]);

  return useCallback(() => placed.current === place, [place]);
}
