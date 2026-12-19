import { useEffect, useState } from "react";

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
  return { element, setElement, first, last, onScroll };
}
