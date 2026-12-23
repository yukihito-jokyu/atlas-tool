// DIF-10。確認する場所の一覧を写すボタン
import type { ChangesResponse } from "./api-types";
import { changePlacesText } from "./changes-place-texts";
import { CopyButton } from "./copy-button";

type CopyPlacesProps = {
  data: ChangesResponse;
  marked: ReadonlySet<string> | undefined;
  cut: string | false;
  loading: boolean;
};

// 印を読み終えるまでは押せない。読む前に写すと、付けた印の抜けた文を写したと知らせてしまう
export function CopyPlaces({ data, marked, cut, loading }: CopyPlacesProps) {
  return (
    <CopyButton
      label="一覧を写す"
      what={`確認する場所 ${(data.places?.length ?? 0).toLocaleString()} 件`}
      textOf={() => changePlacesText(data, marked, cut)}
      disabled={loading}
    />
  );
}
