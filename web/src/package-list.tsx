// 大きいリポジトリで、パッケージを選んでいないときに、図の代わりに出す一覧
import { useMemo } from "react";

import { FoldBox } from "./fold-box";
import { useFolding } from "./folding";
import { foldRow } from "./map-fold";
import { PackageBox } from "./package-box";
import { isTestOnly } from "./package-model";
import type { Package } from "./package-model";

const first = 20;
// 線がなく、横に何個も並ぶので、図の列より多く開く
const step = 100;
const foldKey = "list";
const label = "パッケージの一覧";

export function PackageList({
  packages,
  hideTests,
  open,
  onSelect,
}: {
  packages: Package[];
  hideTests: boolean;
  open: string;
  onSelect: (path: string) => void;
}) {
  const listed = useMemo(() => packages.filter((pkg) => !(hideTests && isTestOnly(pkg))), [packages, hideTests]);
  // 一覧は影響を示さないので、まとめた中のテストを数えない
  const row = listed.map((pkg) => ({ id: pkg.path, test: false }));
  const { shown, more, opened } = foldRow(row, first, open, { key: foldKey, by: step });
  const { area, status, press } = useFolding(open, shown);

  return (
    <div className="map-card" ref={area}>
      <output className="map-status">{status}</output>
      <fieldset className="map-list" aria-label={label} tabIndex={-1}>
        {listed.slice(0, shown).map((pkg) => (
          <PackageBox key={pkg.path} pkg={pkg} mark={undefined} onSelect={onSelect} />
        ))}
        {more && <FoldBox side={label} foldKey={foldKey} more={more} first={first} onPress={press} />}
        {opened && <FoldBox side={label} foldKey={foldKey} more={undefined} first={first} onPress={press} />}
      </fieldset>
    </div>
  );
}
