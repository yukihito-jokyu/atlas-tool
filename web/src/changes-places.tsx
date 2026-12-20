// DIF-08、DIF-09。確認する場所の、一覧と図
import { useId } from "react";

import type { ChangesResponse } from "./api-types";
import { ChangeRows } from "./changes-list";
import { ChangesMap } from "./changes-map";
import { DepthMenu } from "./depth-menu";
import { cutOf, usePlacesView } from "./map-views";
import { PlacesViewSwitch } from "./view-switch";

// 0 件でなければ、見せ方を変えても同じことを、一覧か図の上に書く
function Cautions({ data, view }: { data: ChangesResponse; view: string }) {
  return (
    <>
      {data.places?.some(({ before }) => before) && (
        <p className="place-none">
          {view === "map" ? "「変える前」の箱と点線" : "「変える前は」の行"}
          は、変える前のコードで見つけた場所です。今は呼んでいないことがあります。
        </p>
      )}
      {data.worktree && (
        <p className="place-none">
          名前から開く「つながり」は、最後にプロジェクトを解析したときの結果です。その後に変えたところは、ヘッダーの「解析する」を押すと入ります。
        </p>
      )}
      {!data.worktree && !data.current && (
        <p className="place-none">
          名前から開く「つながり」は、作業中のフォルダを解析した結果です。{data.branch} のコードとは違うことがあります。
        </p>
      )}
    </>
  );
}

function Places({ data, view }: { data: ChangesResponse; view: string }) {
  if (view === "list") {
    return <ChangeRows places={data.places ?? []} entries={data.entries ?? []} />;
  }
  return (
    // 比べたコミットか深さが変われば、別の図として、倍率と送った位置を初めに戻す
    <div key={`${data.baseCommit} ${data.headCommit} ${data.depth}`} className="changes-map">
      <ChangesMap data={data} />
    </div>
  );
}

export function ChangePlaces({ data }: { data: ChangesResponse }) {
  const heading = useId();
  const [view] = usePlacesView();
  const count = data.places?.length ?? 0;
  const cut = data.deeper > 0 && `${cutOf(data.depth)}。その先に ${data.deeper.toLocaleString()} 件`;

  return (
    <section className="place-list" aria-labelledby={heading}>
      <div className="place-head">
        <h2 id={heading}>確認する場所</h2>
        <p className="place-count">
          {count.toLocaleString()} 件{cut && ` · ${cut}`}
        </p>
        <PlacesViewSwitch />
        <span className="changes-depth">
          たどる深さ
          <DepthMenu />
        </span>
      </div>
      {count === 0 ? (
        <p className="place-none">変更した関数を呼んでいるほかの関数は、見つかりませんでした。</p>
      ) : (
        <>
          <Cautions data={data} view={view} />
          <Places data={data} view={view} />
        </>
      )}
    </section>
  );
}
