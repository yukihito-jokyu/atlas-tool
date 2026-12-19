import { useMemo } from "react";

import type { FunctionMapResponse, MapFunction } from "./api-types";
import { PlaceList } from "./place-list";
import { functionPlaces } from "./places";

// 木で呼ばれる側を見ているときも、呼んでいる側を出す。直すと影響を受けるのは、呼んでいる側だけだからである
export function FunctionPlaces({
  data,
  name,
  cut,
  onSelect,
}: {
  data: FunctionMapResponse;
  name: string;
  cut: string | undefined;
  onSelect: (fn: MapFunction) => void;
}) {
  const places = useMemo(() => functionPlaces(data), [data]);
  return (
    <PlaceList
      name={name}
      places={places}
      cut={cut}
      none={`${name} を呼んでいるほかの関数は、このリポジトリの中に見つかりませんでした。`}
      onSelect={onSelect}
    />
  );
}
