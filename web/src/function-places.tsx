import { useMemo } from "react";

import type { FunctionMapResponse, MapFunction } from "./api-types";
import { CopyButton } from "./copy-button";
import { PlaceList } from "./place-list";
import { countText, functionPlaces, functionPlacesText } from "./places";

// 木で呼ばれる側を見ているときも、呼んでいる側を出す。直すと影響を受けるのは、呼んでいる側だけだからである
export function FunctionPlaces({
  data,
  selected,
  cut,
  onSelect,
}: {
  data: FunctionMapResponse;
  selected: MapFunction;
  cut: string | undefined;
  onSelect: (fn: MapFunction) => void;
}) {
  const places = useMemo(() => functionPlaces(data), [data]);
  return (
    <PlaceList
      name={selected.name}
      places={places}
      cut={cut}
      none={`${selected.name} を呼んでいるほかの関数は、このリポジトリの中に見つかりませんでした。`}
      action={
        places.length > 0 && (
          <CopyButton
            label="一覧を写す"
            what={`直したら見る場所 ${countText(places)}`}
            textOf={() => functionPlacesText(selected, places, cut)}
          />
        )
      }
      onSelect={onSelect}
    />
  );
}
