// MAP-10。画面案 Fin-Main、Fin-Function の、図の下の一覧
import { useId, useMemo, useState } from "react";
import type { ReactNode } from "react";

import { Badge } from "./call-badge";
import { Name } from "./map-parts";
import { useImpactView } from "./map-views";
import { countText, stepOfPlace } from "./places";
import type { Place } from "./places";
import { VirtualTree } from "./virtual-tree";
import type { TreeItem } from "./virtual-tree";

type Row<T> = Place<T> & TreeItem;

const rowHeight = 36;
// 開閉しない、1 段だけの行
const item = { level: 1, expanded: undefined };

// cut は、たどる深さで切れているときの、深さの名前。none は、見る場所がない理由。action は、見出しの右に置くボタン
export function PlaceList<T>({
  name,
  places,
  cut,
  none,
  action,
  onSelect,
}: {
  name: string;
  places: Array<Place<T>>;
  cut?: string;
  none: string;
  action?: ReactNode;
  onSelect: (target: T) => void;
}) {
  const heading = useId();
  const [active, setActive] = useState("");
  const [impact] = useImpactView();
  const rows = useMemo(
    () => places.map((place, i): Row<T> => ({ ...place, ...item, setSize: places.length, posInSet: i + 1 })),
    [places],
  );
  const select = ({ target }: Place<T>) => onSelect(target);

  return (
    <section className="place-list" aria-labelledby={heading} data-colored={impact === "show" || undefined}>
      <div className="place-head">
        <h2 id={heading}>{name} を直したら見る場所</h2>
        <p className="place-count">
          {countText(places)}
          {cut && ` · ${cut}`}
        </p>
        {action}
      </div>
      {rows.length === 0 ? (
        <p className="place-none">{none}</p>
      ) : (
        <VirtualTree
          label="直したら見る場所"
          rows={rows}
          rowHeight={rowHeight}
          found={rows.findIndex(({ id }) => id === active)}
          onMove={({ id }) => setActive(id)}
          onEnter={select}
          onPress={select}
          renderRow={(row, props) => {
            const step = stepOfPlace(row);
            const test = row.test ? "テスト" : undefined;
            return (
              <div
                key={row.id}
                {...props}
                className="tree-row place-row"
                aria-label={[row.name, test, step.text, row.detail].filter(Boolean).join(" ")}
                title={`${row.fullName} ${row.detail}`}
                data-path={row.id}
                style={{ top: props["data-index"] * rowHeight }}
              >
                <span className="place-name">
                  <Name dir={row.name} />
                </span>
                <span className="place-note">
                  <Name dir={row.note} />
                </span>
                {test && <Badge kind="test" text={test} />}
                <Badge {...step} />
              </div>
            );
          }}
        />
      )}
    </section>
  );
}
