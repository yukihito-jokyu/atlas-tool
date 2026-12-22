// DIF-08、DIF-09。確認する場所の、一覧と図
import { useId } from "react";

import type { ChangesResponse } from "./api-types";
import { CopyPlaces } from "./changes-copy";
import { ChangeRows } from "./changes-list";
import { ChangesMap } from "./changes-map";
import { useMarks } from "./changes-marks";
import type { Marks } from "./changes-marks";
import { markedText } from "./changes-place-texts";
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

type PlacesProps = {
  data: ChangesResponse;
  view: string;
  marked: ReadonlySet<string> | undefined;
  onMark: (fullName: string, checked: boolean) => void;
};

function Places({ data, view, marked, onMark }: PlacesProps) {
  if (view === "list") {
    return <ChangeRows places={data.places ?? []} entries={data.entries ?? []} marked={marked} onMark={onMark} />;
  }
  return (
    // 比べたコミットか深さが変われば、別の図として、倍率と送った位置を初めに戻す
    <div key={`${data.baseCommit} ${data.headCommit} ${data.depth}`} className="changes-map">
      <ChangesMap data={data} marked={marked} />
    </div>
  );
}

function MarksProblem({ marks }: { marks: Marks }) {
  if (marks.kind === "unreadable") {
    return (
      <p className="changes-marks-failed" role="alert">
        確認した印を読み込めませんでした。atlas が動いているかを確かめて、開き直してください。
      </p>
    );
  }
  if (marks.kind === "read" && marks.failed) {
    return (
      <p className="changes-marks-failed" role="alert">
        確認した印を保存できなかったので、保存してある印に戻しました。もう一度押してください。
      </p>
    );
  }
  return null;
}

export function ChangePlaces({ data }: { data: ChangesResponse }) {
  const heading = useId();
  const [view] = usePlacesView();
  // 選んだ名前でなく見つけた名前にする。選ばずに開いたときと、同じブランチを選んで開いたときで、印を分けない
  const { marks, mark } = useMarks({ branch: data.branch, worktree: data.worktree });
  const places = data.places ?? [];
  // DIF-11。確認した後に、その関数か、たどって届く関数の中身が変わった印は出さない。深さを浅くしたときに、一覧にない関数の印も数えない
  const marked =
    marks.kind === "read"
      ? new Set(
          places
            .filter(({ fullName, digest }) => marks.marked.get(fullName) === digest)
            .map(({ fullName }) => fullName),
        )
      : undefined;
  const count = places.length;
  const done = marked === undefined ? 0 : places.filter(({ fullName }) => marked.has(fullName)).length;
  const digests = new Map(places.map(({ fullName, digest }) => [fullName, digest]));

  function onMark(fullName: string, checked: boolean) {
    mark(fullName, digests.get(fullName) ?? "", checked);
  }
  const cut = data.deeper > 0 && `${cutOf(data.depth)}。その先に ${data.deeper.toLocaleString()} 件`;

  return (
    <section className="place-list" aria-labelledby={heading}>
      <div className="place-head">
        <h2 id={heading}>確認する場所</h2>
        <p className="place-count">
          {marked === undefined ? `${count.toLocaleString()} 件` : markedText(done, count)}
          {cut && ` · ${cut}`}
        </p>
        <PlacesViewSwitch />
        <span className="changes-depth">
          たどる深さ
          <DepthMenu />
        </span>
        {/* 画面案のとおり、一覧のときだけ出す。0 件のときは、渡す場所がないので出さない */}
        {view === "list" && count > 0 && (
          <CopyPlaces data={data} marked={marked} cut={cut} loading={marks.kind === "loading"} />
        )}
      </div>
      <MarksProblem marks={marks} />
      {count === 0 ? (
        <p className="place-none">変更した関数を呼んでいるほかの関数は、見つかりませんでした。</p>
      ) : (
        <>
          <Cautions data={data} view={view} />
          <Places data={data} view={view} marked={marked} onMark={onMark} />
        </>
      )}
    </section>
  );
}
