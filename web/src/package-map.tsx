import { useId, useMemo } from "react";
import type { CSSProperties } from "react";

import type { PackagesResponse } from "./api-types";
import { WarningIcon } from "./icons";
import { layoutLayers } from "./layout";
import type { Edge, Layout, Point } from "./layout";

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

type Package = NonNullable<PackagesResponse["packages"]>[number];

// テストのファイルだけのパッケージは、それ自体がテストなので、別の箱を作らない
function isTestOnly(pkg: Package) {
  return pkg.files === pkg.testFiles;
}

// import のパスには空白を書けないので、パッケージの path と重ならない
function testBoxOf(pkg: Package) {
  return isTestOnly(pkg) ? pkg.path : `${pkg.path} test`;
}

// DIR-06。テストの箱と、テストのファイルの import の線。テスト以外のファイルがあるパッケージでは、テストの箱から、確かめる相手への線も引く
function testsOf(packages: Package[]) {
  const boxes: Array<{ id: string; pkg: Package }> = [];
  const lines: Edge[] = [];
  for (const pkg of packages.filter((p) => p.testFiles > 0)) {
    const from = testBoxOf(pkg);
    if (!isTestOnly(pkg)) {
      boxes.push({ id: from, pkg });
      lines.push({ from, to: pkg.path });
    }
    lines.push(...(pkg.testImports ?? []).map((to) => ({ from, to })));
  }
  return { boxes, lines };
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

function Legend({ tests }: { tests: boolean }) {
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
      {tests && (
        <li>
          <span className="legend-box" data-test="" />
          テスト
        </li>
      )}
    </ul>
  );
}

type Kind = "plain" | "impact" | "test";

const paintOrder: Record<Kind, number> = { test: 0, plain: 1, impact: 2 };

function Lines({ layout, kindOf }: { layout: Layout; kindOf: (from: string, to: string) => Kind }) {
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
        {["plain", "impact", "test"].map((kind) => (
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
      {/* 線は出口や幹、入口を分け合うので、テスト、通常、影響の順に描いて、上の線ほど隠させない */}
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

function PackageBox({
  pkg,
  mark,
  place,
  onSelect,
}: {
  pkg: Package;
  mark: Mark | undefined;
  place: CSSProperties;
  onSelect: (path: string) => void;
}) {
  const testOnly = isTestOnly(pkg);
  const size = `${pkg.files}ファイル · 関数 ${pkg.functions}`;

  return (
    <button
      type="button"
      className="map-box"
      data-mark={mark}
      data-test={testOnly ? "" : undefined}
      aria-pressed={mark === "selected"}
      // 名前を 2 つに分けて並べると、支援技術が間に空白を入れて読むので、見えている文字を 1 つにまとめて渡す
      aria-label={[mark && marks[mark].label, testOnly && "テスト", pkg.dir, size].filter(Boolean).join(" ")}
      title={pkg.path}
      style={place}
      onClick={() => onSelect(pkg.path)}
    >
      {mark && (
        <span className="map-mark">
          {mark === "direct" && <WarningIcon />}
          {marks[mark].label}
        </span>
      )}
      <Name dir={pkg.dir} />
      <span className="map-size">{size}</span>
    </button>
  );
}

// DIR-01。パッケージを import の向きに左から右へ並べ、選んだパッケージを直すと影響を受けるパッケージに色と文字を付ける（MAP-07）
export function PackageMap({
  data,
  hideTests,
  onSelect,
}: {
  data: PackagesResponse;
  hideTests: boolean;
  onSelect: (path: string) => void;
}) {
  const packages = useMemo(
    () => (data.packages ?? []).filter((pkg) => !(hideTests && isTestOnly(pkg))),
    [data.packages, hideTests],
  );
  const tests = useMemo(() => (hideTests ? { boxes: [], lines: [] } : testsOf(packages)), [packages, hideTests]);
  const layout = useMemo(
    () =>
      layoutLayers(
        [...packages.map((pkg) => pkg.path), ...tests.boxes.map((box) => box.id)],
        [...(data.imports ?? []), ...tests.lines],
        spacing,
      ),
    [packages, tests, data.imports],
  );
  const byPath = new Map(packages.map((pkg) => [pkg.path, pkg]));
  const testBoxes = new Map(tests.boxes.map((box) => [box.id, box.pkg]));
  const testLines = new Set(tests.lines.map((line) => line.from));
  const depths = depthsOf(data);
  // 影響が伝わる import。選んだものへ近づく向きに、1 段ずつ進むものだけに色を付ける
  const kindOf = (from: string, to: string): Kind => {
    if (testLines.has(from)) {
      return "test";
    }
    const [a, b] = [depths.get(from), depths.get(to)];
    return a !== undefined && b !== undefined && a === b + 1 ? "impact" : "plain";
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
          <Lines layout={layout} kindOf={kindOf} />
          {layout.boxes.map((box) => {
            const place = {
              left: box.x + padding.left,
              top: box.y + padding.top,
              width: box.width,
              height: box.height,
            };
            const tested = testBoxes.get(box.id);
            const pkg = byPath.get(box.id);
            if (tested) {
              return (
                <div key={box.id} className="map-test" title={`${tested.path} のテスト`} style={place}>
                  <Name dir={tested.dir} />
                  <span className="map-size">テスト · {tested.testFiles}ファイル</span>
                </div>
              );
            }
            return (
              pkg && (
                <PackageBox
                  key={box.id}
                  pkg={pkg}
                  mark={markOf(depths.get(box.id))}
                  place={place}
                  onSelect={onSelect}
                />
              )
            );
          })}
        </div>
      </div>
      <Legend tests={!hideTests && packages.some((pkg) => pkg.testFiles > 0)} />
    </div>
  );
}
