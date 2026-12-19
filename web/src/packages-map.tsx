import { useState } from "react";

import type { PackagesResponse } from "./api-types";
import { useFollowSelected } from "./follow-selected";
import { useImpactView, useOpenColumns, useTestView } from "./map-views";
import { PackageList } from "./package-list";
import { PackageMap } from "./package-map";
import { PackageNear } from "./package-near";

// DIR-01。パッケージがこの数までなら、すべてを描く。これより多いと、図が画面の 2〜3 倍を超え、線をたどれなくなる。
// 「テストを隠す」で切り替わらないよう、解析したすべてのパッケージで数える
const wholeLimit = 30;

// settled が偽の間は、前に選んでいたものの答えを出している
export function PackagesMap({
  data,
  settled,
  onSelect,
}: {
  data: PackagesResponse;
  settled: boolean;
  onSelect: (path: string) => void;
}) {
  const [tests] = useTestView();
  const [impact] = useImpactView();
  const [asked] = useOpenColumns();
  // 選び直すと URL の open はすぐに消えるので、答えが来るまでは、前の図を開いた形のままにする
  const [kept, setKept] = useState(asked);
  if (settled && kept !== asked) {
    setKept(asked);
  }
  const { view, follow } = useFollowSelected(data.selected);

  const packages = data.packages ?? [];
  const large = packages.length > wholeLimit;
  const colored = impact === "show";
  const hideTests = tests === "hide";

  function select(path: string) {
    if (path !== data.selected) {
      follow();
    }
    onSelect(path);
  }

  if (!large) {
    return (
      <div ref={view}>
        {data.selected === "" && colored && (
          <p className="map-hint">パッケージを押すと、直したときに影響するパッケージに色が付きます。</p>
        )}
        <PackageMap data={data} hideTests={hideTests} colored={colored} onSelect={select} />
      </div>
    );
  }
  const shown = { hideTests, open: kept, onSelect: select };
  return (
    <div ref={view}>
      <div className="map-scope">
        <p className="map-hint">
          {data.selected === ""
            ? `パッケージが ${packages.length.toLocaleString()} あるので、図には、選んだものの前後だけを描きます。1 つ押して選んでください。`
            : "選んだものの前後だけを出しています"}
        </p>
        {data.selected !== "" && (
          <button type="button" className="map-back" onClick={() => select("")}>
            パッケージの一覧に戻る
          </button>
        )}
      </div>
      {data.selected === "" ? (
        <PackageList packages={packages} {...shown} />
      ) : (
        <PackageNear data={data} colored={colored} {...shown} />
      )}
    </div>
  );
}
