// ANA-24。git を使えないプロジェクトの理由。use は、そのためにできないこと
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
