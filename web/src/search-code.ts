// SCH-01。検索欄の文字を含むコードの行を、API で探す
import { useEffect, useState } from "react";

import { fetchSearch } from "./api";
import type { SearchResponse } from "./api-types";
import type { Group } from "./search-names";

// 打ち終わりを待つ長さ。続けて打つ間は、探し始めない
const waitMs = 200;
// この 3 通りの書き方の長さが、API の上限に収まる長さ
const maxLength = 200;

type Found = { text: string; response: SearchResponse | null };
// isSearched は、読めたすべてのファイルを探し終えたこと。note は、コードの中の一部か全部を探していない理由
export type CodeSearch = { searching: boolean; isSearched: boolean; groups: Group[]; note: string };

const nothing: CodeSearch = { searching: false, isSearched: false, groups: [], note: "" };
const searching: CodeSearch = { ...nothing, searching: true };
const tooLong: CodeSearch = { ...nothing, note: `コードの中は、${maxLength} 文字までの言葉で探せます。` };
const failed: CodeSearch = {
  ...nothing,
  note: "コードの中は探せませんでした。atlas が動いているかを確かめて、文字を入れ直してください。",
};

// 名前の検索と違い、Go の標準ライブラリではコードを正規化できないので、言葉のほうを、濁点などの書き方ごとに並べる
function spellings(text: string) {
  return [...new Set([text, text.normalize("NFC"), text.normalize("NFD")])];
}

function codeSearchOf({ hits, count, unread }: SearchResponse): CodeSearch {
  const candidates = (hits ?? []).map(({ file, line, text, test }) => ({
    id: `code ${file}:${line}`,
    name: text,
    place: `${file}:${line}`,
    test,
    isCode: true,
    // 関数の単位の line は関数の始まる行で、ほかの行を指せないので、ファイルの単位で開く
    params: { unit: "file", file, function: "", line: String(line) },
  }));
  return {
    searching: false,
    isSearched: true,
    groups: count > 0 ? [{ label: "コードの中", count, candidates }] : [],
    note:
      unread > 0 ? `読めないか、4MB より大きい ${unread.toLocaleString()} 個のファイルの中は、探していません。` : "",
  };
}

// text が空なら探さない。text が変わると、前の探しをやめる
export function useCodeSearch(project: string, text: string): CodeSearch {
  const [found, setFound] = useState<Found | null>(null);
  const isLong = [...text].length > maxLength;

  useEffect(() => {
    if (text === "" || isLong) {
      return;
    }
    const stopping = new AbortController();

    async function run() {
      let response: SearchResponse | null = null;
      try {
        response = await fetchSearch(project, spellings(text), stopping.signal);
      } catch {
        // 下で、探せなかったと伝える
      }
      if (!stopping.signal.aborted) {
        setFound({ text, response });
      }
    }
    const timer = setTimeout(() => void run(), waitMs);

    return () => {
      clearTimeout(timer);
      stopping.abort();
      // 同じ言葉を入れ直したときに、書き換える前の行や、前の失敗を出さない
      setFound(null);
    };
  }, [project, text, isLong]);

  if (text === "") {
    return nothing;
  }
  if (isLong) {
    return tooLong;
  }
  // 前の文字の答えを、今の文字の候補にしない
  if (found?.text !== text) {
    return searching;
  }
  return found.response === null ? failed : codeSearchOf(found.response);
}
