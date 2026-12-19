// つながりの図の欄。ディレクトリとファイルの単位の図が共有する。拡大と縮小、移動もここで受ける（MAP-15）
import { useRef } from "react";
import type { CSSProperties, ReactNode, RefObject } from "react";

import { MinusIcon, PlusIcon } from "./icons";
import type { Layout } from "./layout";
import { padding } from "./map-model";
import { usePan } from "./pan";
import { nextZoom, pressKey, useZoom } from "./zoom";
import type { ZoomAction } from "./zoom";

const hundred = 100;

function textOf(zoom: number) {
  const percent = zoom * hundred;
  return `${percent < 1 ? percent.toFixed(1) : Math.round(percent)}%`;
}

function ZoomControls({ zoom, onZoom }: { zoom: number; onZoom: (action: ZoomAction) => void }) {
  return (
    <div className="map-zoom">
      <fieldset aria-label="図の大きさ">
        {/* disabled にすると、押していた人のフォーカスが消える */}
        <button
          type="button"
          aria-label="縮小する"
          aria-keyshortcuts="-"
          aria-disabled={nextZoom(zoom, "out") === zoom}
          onClick={() => onZoom("out")}
        >
          <MinusIcon />
        </button>
        <output aria-label="図の倍率">{textOf(zoom)}</output>
        <button
          type="button"
          aria-label="拡大する"
          aria-keyshortcuts="+"
          aria-disabled={nextZoom(zoom, "in") === zoom}
          onClick={() => onZoom("in")}
        >
          <PlusIcon />
        </button>
        <button type="button" aria-keyshortcuts="0" onClick={() => onZoom("fit")}>
          全体を表示
        </button>
      </fieldset>
    </div>
  );
}

// picture が変わると、別の図として 100% に戻す
export function MapCard({
  layout,
  area,
  picture = "",
  status,
  legend,
  children,
}: {
  layout: Layout;
  area: RefObject<HTMLDivElement | null>;
  picture?: string;
  status?: string;
  legend: ReactNode;
  children: ReactNode;
}) {
  const card = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLDivElement>(null);
  const size = {
    width: layout.width + padding.left + padding.right,
    height: layout.height + padding.top + padding.bottom,
  };
  const { zoom, frame, act } = useZoom({ card, area, canvas }, size, picture);
  const pan = usePan(area);
  const style: CSSProperties & { "--zoom": number } = { ...size, zoom, "--zoom": zoom };

  return (
    // 図と倍率の部品のどちらにいても、同じキーで動かす
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions
    <div className="map-card" ref={card} onKeyDown={(event) => pressKey(event, area.current, act)}>
      {status !== undefined && <output className="map-status">{status}</output>}
      <div className="map-scroll" ref={area} style={frame} {...pan}>
        <div className="map-canvas" ref={canvas} style={style}>
          {children}
        </div>
      </div>
      <ZoomControls zoom={zoom} onZoom={act} />
      {legend}
    </div>
  );
}
