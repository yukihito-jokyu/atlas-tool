import { useId, useMemo } from "react";

import type { PackagesResponse } from "./api-types";
import { WarningIcon } from "./icons";
import { layoutLayers } from "./layout";
import type { Point } from "./layout";

const spacing = { width: 136, height: 56, gapX: 48, gapY: 40 };
// 上は、いちばん上の箱の上に出す「選択中」などの文字の分を空ける
const padding = { top: 32, left: 16, right: 16, bottom: 16 };

type Mark = "selected" | "direct" | "indirect";

const marks: Record<Mark, { label: string; legend: string }> = {
  selected: { label: "選択中", legend: "選択中" },
  direct: { label: "要確認", legend: "直接に影響" },
  indirect: { label: "間接に影響", legend: "間接に影響" },
};

function depthsOf(data: PackagesResponse) {
  const depths = new Map<string, number>();
  if (data.selected !== "") {
    depths.set(data.selected, 0);
  }
  for (const impact of data.impacts ?? []) {
    depths.set(impact.path, impact.depth);
  }
  return depths;
}

function markOf(depth: number | undefined): Mark | undefined {
  if (depth === undefined) {
    return undefined;
  }
  if (depth === 0) {
    return "selected";
  }
  return depth === 1 ? "direct" : "indirect";
}

function pathOf(points: Point[]) {
  return points.map(([x, y], i) => `${i === 0 ? "M" : "L"} ${x} ${y}`).join(" ");
}

// MAP-09。長い名前は親のフォルダの側から省き、見分けるのに要る最後のフォルダの名前を残す。全部は title で出す
function Name({ dir }: { dir: string }) {
  const cut = dir.lastIndexOf("/") + 1;
  return (
    <b className="map-name">
      <span className="map-parent">{dir.slice(0, cut)}</span>
      <span className="map-last">{dir.slice(cut)}</span>
    </b>
  );
}

function Legend() {
  return (
    <ul className="map-legend" aria-label="凡例">
      <li>
        <span className="legend-line" />
        import している
      </li>
      {Object.entries(marks).map(([mark, { legend }]) => (
        <li key={mark}>
          <span className="legend-box" data-mark={mark} />
          {legend}
        </li>
      ))}
    </ul>
  );
}

// DIR-01。パッケージを import の向きに左から右へ並べ、選んだパッケージを直すと影響を受けるパッケージに色と文字を付ける（MAP-07）
export function PackageMap({ data, onSelect }: { data: PackagesResponse; onSelect: (path: string) => void }) {
  const arrow = useId();
  const packages = useMemo(() => data.packages ?? [], [data.packages]);
  const layout = useMemo(
    () =>
      layoutLayers(
        packages.map((pkg) => pkg.path),
        data.imports ?? [],
        spacing,
      ),
    [packages, data.imports],
  );
  const byPath = new Map(packages.map((pkg) => [pkg.path, pkg]));
  const depths = depthsOf(data);
  // 影響が伝わる import。選んだものへ近づく向きに、1 段ずつ進むものだけに色を付ける
  const isImpact = (from: string, to: string) => {
    const [a, b] = [depths.get(from), depths.get(to)];
    return a !== undefined && b !== undefined && a === b + 1;
  };

  return (
    <div className="map-card">
      <div className="map-scroll">
        <div
          className="map-canvas"
          style={{
            width: layout.width + padding.left + padding.right,
            height: layout.height + padding.top + padding.bottom,
          }}
        >
          <svg
            className="map-lines"
            aria-hidden="true"
            width={layout.width}
            height={layout.height}
            style={{ left: padding.left, top: padding.top }}
          >
            <defs>
              {["plain", "impact"].map((kind) => (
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
            {/* 線は出口や幹を分け合うので、影響の線を後に描いて、通常の線に隠させない */}
            {layout.lines
              .map((line) => ({ line, kind: isImpact(line.from, line.to) ? "impact" : "plain" }))
              .toSorted((x, y) => Number(x.kind === "impact") - Number(y.kind === "impact"))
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
          {layout.boxes.map((box) => {
            const pkg = byPath.get(box.id);
            const mark = markOf(depths.get(box.id));
            const dir = pkg?.dir ?? box.id;
            const size = `${pkg?.files ?? 0}ファイル · 関数 ${pkg?.functions ?? 0}`;
            return (
              <button
                key={box.id}
                type="button"
                className="map-box"
                data-mark={mark}
                aria-pressed={mark === "selected"}
                // 名前を 2 つに分けて並べると、支援技術が間に空白を入れて読むので、見えている文字を 1 つにまとめて渡す
                aria-label={[mark && marks[mark].label, dir, size].filter(Boolean).join(" ")}
                title={box.id}
                style={{ left: box.x + padding.left, top: box.y + padding.top, width: box.width, height: box.height }}
                onClick={() => onSelect(box.id)}
              >
                {mark && (
                  <span className="map-mark">
                    {mark === "direct" && <WarningIcon />}
                    {marks[mark].label}
                  </span>
                )}
                <Name dir={dir} />
                <span className="map-size">{size}</span>
              </button>
            );
          })}
        </div>
      </div>
      <Legend />
    </div>
  );
}
