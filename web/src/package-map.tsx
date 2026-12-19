import { useMemo } from "react";

import type { PackagesResponse } from "./api-types";
import { layoutLayers } from "./layout";
import type { Edge } from "./layout";
import { markOf, padding, spacing } from "./map-model";
import type { Kind } from "./map-model";
import { Legend, Lines } from "./map-parts";
import { PackageBox, TestBox } from "./package-box";
import { isTestOnly, testBoxOf } from "./package-model";
import type { Package } from "./package-model";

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

// DIR-01。パッケージを import の向きに左から右へ並べ、選んだパッケージを直すと影響を受けるパッケージに色と文字を付ける（MAP-07）
export function PackageMap({
  data,
  hideTests,
  colored,
  onSelect,
}: {
  data: PackagesResponse;
  hideTests: boolean;
  colored: boolean;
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
    return colored && a !== undefined && b !== undefined && a === b + 1 ? "impact" : "plain";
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
            const tested = testBoxes.get(box.id);
            const pkg = byPath.get(box.id);
            if (tested) {
              return <TestBox key={box.id} pkg={tested} id={box.id} box={box} />;
            }
            return (
              pkg && (
                <PackageBox
                  key={box.id}
                  pkg={pkg}
                  mark={markOf(depths.get(box.id), colored)}
                  box={box}
                  onSelect={onSelect}
                />
              )
            );
          })}
        </div>
      </div>
      <Legend
        line="import している"
        colored={colored}
        tests={!hideTests && packages.some((pkg) => pkg.testFiles > 0)}
      />
    </div>
  );
}
