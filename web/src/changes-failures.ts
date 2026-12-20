// 「変更の確認」で、ブランチを比べられなかった理由。API は理由を名前で返し、文は画面で持つ
import type { ChangesResponse } from "./api-types";
import { gitProblemText } from "./git-problems";

export const cannotReview = "変更を確かめられません";

const failures: Record<string, { title: string; description: string }> = {
  detached: {
    title: "ブランチにいないので、比べられません",
    description:
      "上のメニューから確かめるブランチを選ぶか、端末でブランチに切り替えてから、もう一度読み込んでください。",
  },
  noBranch: {
    title: "今のブランチに、まだコミットがありません",
    description: "コミットしてから、もう一度読み込んでください。上のメニューから、ほかのブランチも選べます。",
  },
  noBase: {
    title: "比べる先のブランチが見つかりません",
    description:
      "origin の既定のブランチ、main、master を探しましたが、どれもありませんでした。上のメニューから、比べる先を選んでください。",
  },
  noMergeBase: {
    title: "比べる先のブランチと共通のコミットがないので、比べられません",
    description: "上のメニューから、別の比べる先か、比べる先から分かれたブランチを選んでください。",
  },
  shallowClone: {
    title: "履歴が途中までしかないので、比べられません",
    description: "端末で git fetch --unshallow を流してから、もう一度読み込んでください。",
  },
  partialClone: {
    title: "ファイルの中身が手元にないので、比べられません",
    description: "部分 clone では、取得していない中身を読みに行きません。--filter を付けずに clone し直してください。",
  },
  noGo: {
    title: "Go が見つからないので、解析できません",
    description: "https://go.dev/dl/ から Go を入れて、atlas を起動し直してください。",
  },
  noGoMod: {
    title: "変更の後のコードに、go.mod が見つかりません",
    description: "確かめるブランチのコミットに、プロジェクトのフォルダの go.mod があるかを確かめてください。",
  },
  nothingReadable: {
    title: "変更の後のコードに、読めるパッケージがありません",
    description:
      "確かめるブランチに切り替え、端末で go build ./... を流して出た誤りを直し、コミットしてから、もう一度読み込んでください。",
  },
};

const otherFailure = {
  title: "ブランチの変更を解析できませんでした",
  description: "詳しい理由は、atlas を起動した端末に出しています。",
};

const reselect = "名前を変えたか、消したのかもしれません。上のメニューから選び直してください。";

export function failureText({ problem, branch, base }: ChangesResponse) {
  if (problem === "branchGone") {
    return { title: `確かめるブランチ ${branch} が見つかりません`, description: reselect };
  }
  if (problem === "baseGone") {
    return { title: `比べる先のブランチ ${base} が見つかりません`, description: reselect };
  }
  const known = Object.hasOwn(failures, problem) ? failures[problem] : undefined;
  return known ?? gitProblemText(problem, cannotReview) ?? otherFailure;
}
