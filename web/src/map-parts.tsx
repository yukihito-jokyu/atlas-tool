// つながりの図で、ディレクトリとファイルの単位が共有する部品（MAP-07、MAP-09）
import { useId } from "react";

import type { Layout, Point } from "./layout";
import { marks, padding } from "./map-model";
import type { Kind } from "./map-model";

const paintOrder: Record<Kind, number> = { test: 0, before: 1, plain: 2, impact: 3 };

function pathOf(points: Point[]) {
  return points.map(([x, y], i) => `${i === 0 ? "M" : "L"} ${x} ${y}`).join(" ");
}

// MAP-09。長い名前は親のフォルダや型の側から省き、見分けるのに要る最後の名前を残す
export function Name({ dir, separator = "/" }: { dir: string; separator?: string }) {
  const cut = dir.lastIndexOf(separator) + 1;
  return (
    <b className="map-name">
      <span className="map-parent">{dir.slice(0, cut)}</span>
      <span className="map-last">{dir.slice(cut)}</span>
    </b>
  );
}

// MAP-09。名前の全部は、指した箱のそばに出す。図の欄は横に送れて外が切れるので、欄の外へ出せる位置に置く（file-map.css）
export function FullName({ text }: { text: string }) {
  return (
    <span className="map-full" aria-hidden="true">
      {text}
    </span>
  );
}

export function Lines({ layout, kindOf }: { layout: Layout; kindOf: (from: string, to: string) => Kind }) {
  const arrow = useId();

  return (
    <svg
      className="map-lines"
      aria-hidden="true"
      width={layout.width}
      height={layout.height}
      style={{ left: padding.left, top: padding.top }}
    >
      <defs>
        {["plain", "impact", "test", "before"].map((kind) => (
          <marker
            key={kind}
            id={`${arrow}-${kind}`}
            className={`map-arrow-${kind}`}
            orient="auto"
            markerWidth="5"
            markerHeight="5"
            refX="4"
            refY="2"
          >
            <path d="M0 0 L4 2 L0 4 Z" />
          </marker>
        ))}
      </defs>
      {/* 線は出口や幹、入口を分け合うので、テスト、変える前、通常、影響の順に描いて、上の線ほど隠させない */}
      {layout.lines
        .map((line) => ({ line, kind: kindOf(line.from, line.to) }))
        .toSorted((x, y) => paintOrder[x.kind] - paintOrder[y.kind])
        .map(({ line, kind }) => (
          <path
            key={`${line.from} ${line.to}`}
            className={`map-line map-line-${kind}`}
            d={pathOf(line.points)}
            markerEnd={`url(#${arrow}-${kind})`}
            data-from={line.from}
            data-to={line.to}
          />
        ))}
    </svg>
  );
}

// MAP-07。色のほかに、線の太さと点線、枠の太さと点線でも分ける。colored が偽なら、影響の色の項目を出さない（MAP-08）
export function Legend({ line, colored, tests }: { line: string; colored: boolean; tests: boolean }) {
  const shown = colored ? Object.entries(marks) : Object.entries(marks).filter(([mark]) => mark === "selected");
  return (
    <ul className="map-legend" aria-label="凡例">
      <li>
        <span className="legend-line" />
        {line}
      </li>
      {colored && (
        <li>
          <span className="legend-line" data-kind="impact" />
          影響が伝わる
        </li>
      )}
      {shown.map(([mark, { legend }]) => (
        <li key={mark}>
          <span className="legend-box" data-mark={mark} />
          {legend}
        </li>
      ))}
      {tests && (
        <li>
          <span className="legend-box" data-test="" />
          <span className="legend-line" data-kind="test" />
          テスト
        </li>
      )}
    </ul>
  );
}
