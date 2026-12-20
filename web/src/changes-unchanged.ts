// DIF-15。変更した関数がないときに、何が変わっていないのかを出す文
import type { ChangesResponse } from "./api-types";

// 比べる範囲に、確かめるものがないとき
function nothingText({ branch, base, commits, files, worktree }: ChangesResponse) {
  if (worktree) {
    if (files > 0) {
      return null;
    }
    return {
      title: "まだコミットしていない変更はありません",
      description:
        "作業中のフォルダは、最後のコミットと同じです。コミットした変更は、上のメニューからブランチを選ぶと確かめられます。",
    };
  }
  if (branch === base) {
    return {
      title: `確かめるブランチと比べる先が、どちらも ${base} です`,
      description: "上のメニューから、変更を確かめるブランチを選んでください。",
    };
  }
  if (commits === 0) {
    return {
      title: `${base} にないコミットはありません`,
      description: `${branch} は、もう ${base} に取り込まれたか、${base} から分かれた後に、まだコミットしていません。`,
    };
  }
  return null;
}

export function unchangedText(data: ChangesResponse) {
  const { base, commits, files, goFiles } = data;
  const nothing = nothingText(data);
  if (nothing !== null) {
    return nothing;
  }
  if (files === 0) {
    return {
      title: "ファイルの中身は変わっていません",
      description: `コミットは ${commits.toLocaleString()} 件ありますが、変更を元に戻したか、中身のないコミットなので、${base} から分かれた時点と同じです。`,
    };
  }
  if (goFiles === 0) {
    return {
      title: "Go のファイルは変わっていません",
      description: `ほかのファイルが ${files.toLocaleString()} 件変わっていますが、影響を調べるのは Go のファイルだけです。`,
    };
  }
  if ((data.unread ?? []).length > 0) {
    return {
      title: "変更した関数は見つかりませんでした",
      description: "解析に入っていない Go のファイルが変わっているので、ないとは言い切れません。",
    };
  }
  if ((data.functions ?? []).length > 0) {
    return {
      title: "テストのほかに、変更した関数はありません",
      description: "テストの関数は、数にも影響にも入れません。",
    };
  }
  return {
    title: "変更した関数は 0 件です",
    description: "Go のファイルは変わっていますが、関数は変わっていません。型、変数、コメントだけの変更は数えません。",
  };
}
