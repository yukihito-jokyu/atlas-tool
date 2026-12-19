import { WarningIcon } from "./icons";
import type { Box } from "./layout";
import { marks, placeOf } from "./map-model";
import type { Mark } from "./map-model";
import { FullName, Name } from "./map-parts";
import { isTestOnly } from "./package-model";
import type { Package } from "./package-model";

// box がなければ、並べた順に置く
export function PackageBox({
  pkg,
  mark,
  box,
  onSelect,
}: {
  pkg: Package;
  mark: Mark | undefined;
  box?: Box;
  onSelect: (path: string) => void;
}) {
  const testOnly = isTestOnly(pkg);
  const size = `${pkg.files}ファイル · 関数 ${pkg.functions}`;

  return (
    <button
      type="button"
      className="map-box"
      data-path={pkg.path}
      data-mark={mark}
      data-test={testOnly ? "" : undefined}
      aria-pressed={mark === "selected"}
      // 名前を 2 つに分けて並べると、支援技術が間に空白を入れて読むので、見えている文字を 1 つにまとめて渡す
      aria-label={[mark && marks[mark].label, testOnly && "テスト", pkg.dir, size].filter(Boolean).join(" ")}
      style={box && placeOf(box)}
      onClick={() => onSelect(pkg.path)}
    >
      {mark && (
        <span className="map-mark">
          {mark === "direct" && <WarningIcon />}
          {marks[mark].label}
        </span>
      )}
      <Name dir={pkg.dir} />
      {/* 数が大きいと 1 行に入らないので、「関数」の前で折る */}
      <span className="map-size">
        {pkg.files}ファイル · <span className="map-functions">関数 {pkg.functions}</span>
      </span>
      <FullName text={pkg.path} />
    </button>
  );
}

// DIR-06
export function TestBox({ pkg, id, box }: { pkg: Package; id: string; box: Box }) {
  return (
    <div className="map-test" data-path={id} title={`${pkg.path} のテスト`} style={placeOf(box)}>
      <Name dir={pkg.dir} />
      <span className="map-size">テスト · {pkg.testFiles}ファイル</span>
    </div>
  );
}
