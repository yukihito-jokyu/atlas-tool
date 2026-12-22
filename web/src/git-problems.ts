// ANA-24。git を使えないプロジェクトの理由。use は、そのためにできないこと
import { useEffect, useState } from "react";

import { fetchGitProblem } from "./api";

const gitProblems: Record<string, { cause: string; fix: string }> = {
  outsideGit: {
    cause: "git で管理していないフォルダなので",
    fix: "フォルダを git で管理する（git init してコミットする）と使えます。「つながり」と「入口から見る」は、このまま使えます。",
  },
  noGit: {
    cause: "git が見つからないので",
    fix: "https://git-scm.com/downloads から git を入れて、atlas を起動し直してください。",
  },
};

export function gitProblemText(problem: string, use: string) {
  const reason = Object.hasOwn(gitProblems, problem) ? gitProblems[problem] : undefined;
  return reason && { title: `${reason.cause}、${use}`, description: reason.fix };
}

// 理由を読めないときは、git の外と言わずに、そのまま画面を出す。読み込みは、晴天の決まりで 0.3 秒までは何も出さない
export function useGitProblem(project: string) {
  const [problem, setProblem] = useState<string | null>(null);

  useEffect(() => {
    let stopped = false;

    async function check() {
      let found = "";
      try {
        found = await fetchGitProblem(project);
      } catch {
        found = "";
      }
      if (!stopped) {
        setProblem(found);
      }
    }
    void check();

    return () => {
      stopped = true;
    };
  }, [project]);

  return problem;
}
