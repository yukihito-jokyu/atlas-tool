// RUL-06。構造のルールの画面で開いた、違反の場所
import type { RuleItem } from "./api-types";
import { useScreenParam } from "./screens";

// 開いた違反の場所。URL の file と line で持つので、「戻る」で前の場所に戻れる
export type OpenedPlace = { file: string; line: number };

// URL の場所が、どの import の違反にも当たらなければ、atlas.yml を出す。直して確かめ直した後に、違反でない行を開いたままにしない
export function useOpenedPlace(results: RuleItem[]): OpenedPlace | null {
  const [file] = useScreenParam("file", "", () => true);
  const [line] = useScreenParam("line", "", (value) => /^[1-9]\d*$/u.test(value));
  if (line === "") {
    return null;
  }
  const n = Number(line);
  const found = results.some(
    (rule) => rule.kind !== "has-test" && (rule.violations ?? []).some((v) => v.file === file && v.line === n),
  );
  return found ? { file, line: n } : null;
}

// 開ける違反の場所があるか。テストがない違反だけなら、場所を並べないので、押し方の案内も出さない
export function hasPlaces(results: RuleItem[]) {
  return results.some((rule) => rule.kind !== "has-test" && (rule.violations ?? []).length > 0);
}
