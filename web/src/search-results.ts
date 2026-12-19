// SCH-01〜SCH-03。検索欄の文字に当たる候補と、候補を出せない理由の文
import { useCallback, useMemo, useState } from "react";

import { fetchNames } from "./api";
import { useKeptLoaded } from "./loaded";
import { useCodeSearch } from "./search-code";
import type { CodeSearch } from "./search-code";
import { kindsOf, search } from "./search-names";
import type { Group, Kinds } from "./search-names";

const problems = {
  noProject: "プロジェクトを選ぶと、その中のファイル、関数、コードを探せます。",
  loading: "探す名前を読み込んでいます。",
  notAnalyzed: "このプロジェクトには、使える解析の結果がありません。解析が終わると探せます。",
  error: "探す名前を読み込めませんでした。atlas が動いているかを確かめて、文字を入れ直してください。",
};

// 名前は、検索欄に入るたびに 1 度だけ読み、打つたびには読まない。解析し直した後に戻ると、新しい名前になる
function useKinds(project: string): { kinds: Kinds | keyof typeof problems; read: () => void } {
  const [reads, setReads] = useState(0);
  const load = useCallback(async () => {
    if (reads === 0 || project === "") {
      return null;
    }
    const names = await fetchNames(project);
    return names === null ? "notAnalyzed" : kindsOf(names);
  }, [reads, project]);
  const state = useKeptLoaded(load);
  const read = useCallback(() => setReads((count) => count + 1), []);

  if (project === "") {
    return { kinds: "noProject", read };
  }
  if (state.kind === "error") {
    return { kinds: "error", read };
  }
  return { kinds: (state.kind === "done" && state.value) || "loading", read };
}

function messageOf(kinds: Kinds | keyof typeof problems, groups: Group[], code: CodeSearch, text: string) {
  if (typeof kinds === "string") {
    return problems[kinds];
  }
  if (groups.length > 0) {
    const counts = groups.map((group) => `${group.label} ${group.count.toLocaleString()} 件`).join("、");
    return code.note === "" ? counts : `${counts}。${code.note}`;
  }
  if (code.searching) {
    return "関数とファイルの名前にはありません。コードの中を探しています。";
  }
  return code.isSearched
    ? `「${text}」を含む関数とファイルの名前も、コードの行もありません。解析した Go のファイルの、名前と今の中身から探しました。文字を減らすか、つづりを確かめてください。${code.note}`
    : `「${text}」を名前に含む関数とファイルはありません。${code.note}`;
}

// text は、前後の空白を除いた文字。候補を出さない間は空にする
export function useSearchResults(project: string, text: string) {
  const { kinds, read } = useKinds(project);
  const named = useMemo(() => (typeof kinds === "string" ? [] : search(kinds, text)), [kinds, text]);
  // 名前より先に出すと、後から上に入る名前の分だけ、押そうとした行がずれる
  const code = useCodeSearch(project, typeof kinds === "string" ? "" : text);
  const groups = [...named, ...code.groups];

  return {
    groups,
    code,
    message: text === "" ? "" : messageOf(kinds, groups, code, text),
    loading: kinds === "loading" || code.searching,
    read,
    retry: () => {
      if (kinds === "error" || kinds === "notAnalyzed") {
        read();
      }
    },
  };
}
