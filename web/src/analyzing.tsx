import { useEffect, useState } from "react";

import { leave, useCancel } from "./analyzing-cancel";
import type { Canceling } from "./analyzing-cancel";
import { readAnalysis, startAnalysis } from "./api";
import type { AnalysisResponse } from "./api-types";
import { StageDoneIcon, StageRunningIcon } from "./icons";
import { useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// 段階は数秒で進むことが多く、atlas は同じ PC で動くので、1 秒ごとに読んでも重くない
const pollMs = 1000;

// ANA-11 の順。count は、終わった段階に出す数
const stages = [
  { id: "readFiles", label: "ファイルを読む", count: (a: AnalysisResponse) => a.files },
  { id: "findFunctions", label: "関数を見つける", count: (a: AnalysisResponse) => a.functions },
  { id: "traceCalls", label: "つながりを調べる", count: (a: AnalysisResponse) => a.calls },
  { id: "matchTests", label: "テストを対応づける", count: () => null },
];

const leaveTo: Record<string, ScreenId> = { analyzed: "graph", failed: "analyze-error" };

type Watch =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "missing" }
  | { kind: "analyzing"; analysis: AnalysisResponse; current: number };

function currentStage(analysis: AnalysisResponse) {
  const current = stages.findIndex(({ id }) => id === analysis.stage);
  if (analysis.state !== "analyzing" || (current === -1 && analysis.stage !== "waiting")) {
    throw new Error(`analysis: unknown state ${analysis.state} ${analysis.stage}`);
  }
  return current;
}

function useAnalysis(project: string) {
  const [watch, setWatch] = useState<Watch>({ kind: "loading" });
  const { paused, canceling, cancel } = useCancel(project);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    async function poll() {
      try {
        let analysis = await readAnalysis(project);
        if (paused.current) {
          if (!stopped) {
            timer = setTimeout(() => void poll(), pollMs);
          }
          return;
        }
        // 開くたびに始めると、戻るや読み直しのたびに、未コミットの変更があるフォルダを解析し直す
        if (analysis?.state === "notAnalyzed") {
          analysis = await startAnalysis(project);
        }
        if (stopped) {
          return;
        }
        if (analysis === null) {
          setWatch({ kind: "missing" });
          return;
        }
        const next = leaveTo[analysis.state];
        if (next !== undefined) {
          leave(next, { project });
          return;
        }
        setWatch({ kind: "analyzing", analysis, current: currentStage(analysis) });
        timer = setTimeout(() => void poll(), pollMs);
      } catch {
        if (!stopped) {
          setWatch({ kind: "error" });
        }
      }
    }
    void poll();

    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [project, paused]);

  return { watch, canceling, cancel };
}

function formatStarted({ started }: AnalysisResponse) {
  return new Date(started).toLocaleTimeString("ja-JP", { hour: "2-digit", minute: "2-digit" });
}

const soonSeconds = 5;
const secondStep = 10;
const lastSecondsShown = 50;
const minute = 60;
const wholePercent = 100;

// 1 秒ごとに読んでも、出す文がちらつかないように丸める。切り上げなので、残りの秒数が減れば、出す時間も増えない
function formatRemaining(seconds: number) {
  if (seconds <= soonSeconds) {
    return "もうすぐ";
  }
  if (seconds <= lastSecondsShown) {
    return `あと${Math.ceil(seconds / secondStep) * secondStep}秒ほど`;
  }
  return `あと${Math.ceil(seconds / minute)}分ほど`;
}

// 見積もれないうちは、割合も残り時間も出さない
function Estimate({ analysis: { percent, remaining } }: { analysis: AnalysisResponse }) {
  if (percent === 0) {
    return null;
  }
  return (
    <div className="analyzing-estimate">
      <div className="analyzing-estimate-text">
        <h2>{percent}%</h2>
        <span className="analyzing-remaining">{formatRemaining(remaining)}</span>
      </div>
      <progress className="analyzing-bar" value={percent} max={wholePercent} aria-label="解析の進み具合" />
    </div>
  );
}

type StageState = "waiting" | "running" | "done";

function stageState(index: number, current: number): StageState {
  if (current === -1 || index > current) {
    return "waiting";
  }
  return index === current ? "running" : "done";
}

function Stage({
  stage,
  state,
  analysis,
}: {
  stage: (typeof stages)[number];
  state: StageState;
  analysis: AnalysisResponse;
}) {
  switch (state) {
    case "waiting": {
      return (
        <li className="analyzing-stage">
          <span className="analyzing-waiting-mark" aria-hidden="true" />
          <span className="analyzing-stage-name">{stage.label}</span>
          <span className="analyzing-stage-state">待っています</span>
        </li>
      );
    }
    case "running": {
      return (
        <li className="analyzing-stage analyzing-stage-running">
          <StageRunningIcon />
          <span className="analyzing-stage-name">{stage.label}</span>
          <span className="analyzing-stage-state">進めています</span>
        </li>
      );
    }
    case "done": {
      return (
        <li className="analyzing-stage analyzing-stage-done">
          <StageDoneIcon />
          <span className="analyzing-stage-name">{stage.label}</span>
          <span className="analyzing-stage-state">{stage.count(analysis)?.toLocaleString("ja-JP") ?? "済み"}</span>
        </li>
      );
    }
  }
}

// グラフを描く前の形だけを見せる飾り。列ごとの箱の数は画面案のまま。中の文字は key にだけ使う
const previewColumns = [["a"], ["b", "c"], ["d", "e"], ["f", "g", "h"]];

function Head({ place }: { place?: string }) {
  return (
    <div className="analyzing-head">
      <h1>解析しています</h1>
      {place !== undefined && <span className="analyzing-place">{place}</span>}
    </div>
  );
}

function Progress({
  project,
  analysis,
  current,
  canceling,
  onCancel,
}: {
  project: string;
  analysis: AnalysisResponse;
  current: number;
  canceling: Canceling;
  onCancel: () => void;
}) {
  const place = [project, analysis.branch, `開始 ${formatStarted(analysis)}`].filter((part) => part !== "");
  const running = stages[current];
  return (
    <>
      <Head place={place.join(" · ")} />
      <div className="analyzing-card">
        <Estimate analysis={analysis} />
        <ol className="analyzing-stages" aria-label="解析の段階">
          {stages.map((stage, index) => (
            <Stage key={stage.id} stage={stage} state={stageState(index, current)} analysis={analysis} />
          ))}
        </ol>
      </div>
      <div className="analyzing-preview" aria-hidden="true">
        {previewColumns.map((boxes) => (
          <div key={boxes.join()} className="analyzing-preview-column">
            {boxes.map((box) => (
              <span key={box} className="analyzing-preview-box" />
            ))}
          </div>
        ))}
      </div>
      <div className="analyzing-foot">
        <p className="analyzing-note">
          終わると「つながり」を開きます。この画面を離れても解析は続きます。
          {analysis.previous !== "" && "やめると、前回の結果が残ります。"}
        </p>
        <button className="analyzing-cancel" type="button" disabled={canceling === "canceling"} onClick={onCancel}>
          やめる
        </button>
      </div>
      {canceling === "failed" && (
        <p className="analyzing-cancel-error" role="alert">
          解析をやめられませんでした。atlas が動いているかを確かめて、もう一度押してください。
        </p>
      )}
      {/* 段階が進むたびに、支援技術に 1 行で知らせる。一覧ごと知らせると、毎回 4 行を読み上げる */}
      <output className="visually-hidden">
        {running === undefined ? "ほかのプロジェクトの解析が終わるのを待っています" : `${running.label}を進めています`}
      </output>
    </>
  );
}

function Body({ project, onRetry, focusRetry }: Retry & { project: string }) {
  const { watch, canceling, cancel } = useAnalysis(project);

  switch (watch.kind) {
    case "loading": {
      return (
        <>
          <Head />
          <StateView kind="loading" label="解析の様子を読み込んでいます">
            <span className="analyzing-skeleton" />
          </StateView>
        </>
      );
    }
    case "error": {
      return (
        <>
          <Head />
          <StateView
            kind="error"
            title="解析の様子を読み込めませんでした"
            description="atlas が動いているかを確かめて、もう一度読み込んでください。"
            onRetry={onRetry}
            focusRetry={focusRetry}
          />
        </>
      );
    }
    case "missing": {
      return (
        <>
          <Head />
          <StateView
            kind="empty"
            title="プロジェクトが見つかりません"
            description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
          />
        </>
      );
    }
    case "analyzing": {
      return (
        <Progress
          project={project}
          analysis={watch.analysis}
          current={watch.current}
          canceling={canceling}
          onCancel={() => void cancel()}
        />
      );
    }
  }
}

// 見出しの行に、読み込んだプロジェクトとブランチを出すので、読み直すときは見出しから作り直す
function AnalyzingPage(retry: Retry) {
  const [project] = useScreenParam("project", "", () => true);

  if (project === "") {
    return (
      <div className="analyzing">
        <Head />
        <StateView
          kind="empty"
          title="プロジェクトを選んでいません"
          description="プロジェクトの一覧から、解析中のプロジェクトの「様子を見る」を押してください。"
        />
      </div>
    );
  }
  return (
    <div className="analyzing">
      <Body key={project} project={project} {...retry} />
    </div>
  );
}

export function Analyzing() {
  return <Reloadable view={AnalyzingPage} />;
}
