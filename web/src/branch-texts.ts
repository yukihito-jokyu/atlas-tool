import type { BranchItem } from "./api-types";
import { formatDate } from "./time";

// DIF-14。範囲にコミットがなければ、その最後の日付もない
export function commitsText({ commits, last }: { commits: number; last: string }) {
  const count = `${commits.toLocaleString()}件のコミット`;
  return commits === 0 ? count : `${count} · ${formatDate(last)}`;
}

export function lastText({ last }: BranchItem) {
  return `最後のコミット ${formatDate(last)}`;
}
