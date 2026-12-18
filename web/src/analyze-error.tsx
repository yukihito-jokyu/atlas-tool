import { useEffect, useState } from "react";

import { fetchProjects, readAnalysis, startAnalysis } from "./api";
import type { AnalysisResponse } from "./api-types";
import { ErrorIcon } from "./icons";
import { screenHref, useScreenParam } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";
import { formatTime } from "./time";

// ANA-13。API は理由を名前で返し、文は画面で持つ。branch が空なら、作業中のフォルダを解析した
const reasons: Record<string, (branch: string, fromURL: boolean) => { title: string; fix: string }> = {
  noGoMod: (branch) => ({
    title: "go.mod を読めませんでした。",
    fix: `${branch === "" ? "作業中のフォルダ" : `${branch} の最新のコミット`}で go.mod が見つかりません。リポジトリの一番上に go.mod があるか、設定の「解析しないフォルダ」に入っていないかを確かめてください。`,
  }),
  noGo: () => ({
    title: "Go が見つかりませんでした。",
    fix: "解析には Go が要ります。https://go.dev/dl/ から入れ、端末で go version が動くことを確かめてから、atlas を起動し直してください。",
  }),
  // URL から追加したプロジェクトは、ブランチが空でも、新しいコミットの取得に git を使う
  noGit: (branch) => ({
    title: "git が見つかりませんでした。",
    fix: `${branch === "" ? "新しいコミットを取得する" : `ブランチ ${branch} を読む`}には git が要ります。https://git-scm.com/downloads から入れてから、atlas を起動し直してください。`,
  }),
  // ブランチが空なのは、URL から追加したプロジェクトの既定のブランチが、取得元で消えたとき
  // URL から追加したプロジェクトでは、取得したブランチが手元に残っていても、取得元から消えると当たる
  noBranch: (branch, fromURL) => {
    if (branch === "") {
      return {
        title: "解析するブランチが見つかりませんでした。",
        fix: "取得元のリポジトリから、取得したブランチが消えています。設定で、解析するブランチの名前を確かめてください。",
      };
    }
    return {
      title: `ブランチ ${branch} が見つかりませんでした。`,
      fix: fromURL
        ? `取得元のリポジトリから ${branch} が消えています。設定で、解析するブランチの名前を確かめてください。`
        : `ローカルにも origin にも ${branch} がありません。設定で、解析するブランチの名前を確かめてください。`,
    };
  },
  partialClone: (branch) => ({
    title: `${branch} のファイルの中身が手元にありませんでした。`,
    fix: "部分 clone（--filter を付けた clone）では、取得していない中身を読みに行きません。そのブランチに切り替えて中身を取得するか、--filter を付けずに clone し直してから、もう一度解析してください。",
  }),
  nothingReadable: () => ({
    title: "読めるパッケージがありませんでした。",
    fix: "Go のファイルが 1 つもないか、すべてのパッケージに誤りがあります。解析するフォルダに Go のファイルがあるかを確かめ、端末で go build ./... を流して出た誤りを直してから、もう一度解析してください。",
  }),
  unreachable: () => ({
    title: "リポジトリから新しいコミットを取得できませんでした。",
    fix: "リポジトリが消えたか、この端末の git に読む権限がありません。端末で git fetch できるかを確かめてから、もう一度解析してください。",
  }),
  offline: () => ({
    title: "GitHub につながりませんでした。",
    fix: "解析の前に、新しいコミットを取得できませんでした。ネットワークを確かめて、もう一度解析してください。",
  }),
  timeout: () => ({
    title: "新しいコミットの取得が 10 分で終わりませんでした。",
    fix: "ネットワークを確かめて、もう一度解析してください。",
  }),
  fetchFailed: () => ({
    title: "新しいコミットを取得できませんでした。",
    fix: "端末で git fetch できるかを確かめてから、もう一度解析してください。",
  }),
  stopped: () => ({
    title: "解析の途中で atlas を止めました。",
    fix: "解析は終わっていません。もう一度解析してください。",
  }),
};

// 知らない理由も、ここに入れる
const otherReason = {
  title: "解析の途中で問題が起きました。",
  fix: "詳しい理由は、atlas を起動した端末に出しています。それを確かめてから、もう一度解析してください。",
};

function reasonOf({ reason, branch }: AnalysisResponse, fromURL: boolean) {
  // constructor のような、Object から受け継いだ名前を、理由として呼ばない
  const make = Object.hasOwn(reasons, reason) ? reasons[reason] : undefined;
  return make === undefined ? otherReason : make(branch, fromURL);
}

type Watch =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "missing" }
  | { kind: "failed"; analysis: AnalysisResponse; fromURL: boolean };

// 一覧は、URL から追加したプロジェクトの場所に、登録したときに直した GitHub の URL を返す。https か SSH の形のどちらかになる。
// 読めなければ、これまでどおりフォルダとして案内する
async function readFromURL(project: string) {
  try {
    const projects = await fetchProjects();
    return projects.some(
      ({ name, location }) =>
        name === project && (location.startsWith("https://github.com/") || location.startsWith("git@github.com:")),
    );
  } catch {
    return false;
  }
}

function useFailure(project: string): Watch {
  const [watch, setWatch] = useState<Watch>({ kind: "loading" });

  useEffect(() => {
    let stopped = false;

    async function load() {
      try {
        const [analysis, fromURL] = await Promise.all([readAnalysis(project), readFromURL(project)]);
        if (stopped) {
          return;
        }
        if (analysis === null) {
          setWatch({ kind: "missing" });
          return;
        }
        if (analysis.state !== "failed") {
          // 起動し直した後などに開くと、もう失敗していない。履歴に積むと、「戻る」でまた移される
          const next = analysis.state === "analyzed" ? "graph" : "analyzing";
          globalThis.location.replace(screenHref(next, { project }));
          return;
        }
        setWatch({ kind: "failed", analysis, fromURL });
      } catch {
        if (!stopped) {
          setWatch({ kind: "error" });
        }
      }
    }
    void load();

    return () => {
      stopped = true;
    };
  }, [project]);

  return watch;
}

type Start = "idle" | "starting" | "error" | "missing";

const missing = (
  <StateView
    kind="empty"
    title="プロジェクトが見つかりません"
    description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
  />
);

function Failure({ project, analysis, fromURL }: { project: string; analysis: AnalysisResponse; fromURL: boolean }) {
  const [start, setStart] = useState<Start>("idle");

  async function analyzeAgain() {
    setStart("starting");
    try {
      const started = await startAnalysis(project);
      if (started === null) {
        setStart("missing");
        return;
      }
      // 履歴に積むと、解析が終わった後の「戻る」で、古い失敗の画面に戻る
      globalThis.location.replace(screenHref("analyzing", { project }));
    } catch {
      setStart("error");
    }
  }

  if (start === "missing") {
    return missing;
  }

  const { title, fix } = reasonOf(analysis, fromURL);
  const previous =
    analysis.previous === ""
      ? "前回の結果はありません"
      : `前回の結果(${formatTime(analysis.previous)})はそのまま見られます`;
  const meta = [analysis.failed === "" ? "" : formatTime(analysis.failed), analysis.branch, previous].filter(
    (part) => part !== "",
  );

  return (
    <div className="analyze-error-card">
      <span className="analyze-error-icon">
        <ErrorIcon />
      </span>
      <h2>{project}</h2>
      <p className="analyze-error-reason">
        {title}
        <br />
        {fix}
      </p>
      <p className="analyze-error-meta">{meta.join(" · ")}</p>
      <div className="analyze-error-actions">
        <button type="button" disabled={start === "starting"} onClick={() => void analyzeAgain()}>
          もう一度解析する
        </button>
        {analysis.previous !== "" && <a href={screenHref("graph", { project })}>前回の結果を見る</a>}
        <a href={screenHref("project-settings", { project })}>設定を開く</a>
      </div>
      {start === "error" && (
        <p role="alert">解析を始められませんでした。atlas が動いているかを確かめて、もう一度押してください。</p>
      )}
    </div>
  );
}

function Body({ project, onRetry, focusRetry }: Retry & { project: string }) {
  const watch = useFailure(project);

  switch (watch.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="解析の結果を読み込んでいます">
          <span className="analyze-error-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="解析の結果を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "missing": {
      return missing;
    }
    case "failed": {
      return <Failure project={project} analysis={watch.analysis} fromURL={watch.fromURL} />;
    }
  }
}

function AnalyzeErrorPage(retry: Retry) {
  const [project] = useScreenParam("project", "", () => true);

  if (project === "") {
    return (
      <StateView
        kind="empty"
        title="プロジェクトを選んでいません"
        description="プロジェクトの一覧から、失敗したプロジェクトの「理由を見る」を押してください。"
      />
    );
  }
  return <Body key={project} project={project} {...retry} />;
}

export function AnalyzeError() {
  return (
    <div className="analyze-error">
      <h1>解析できませんでした</h1>
      <Reloadable view={AnalyzeErrorPage} />
    </div>
  );
}
