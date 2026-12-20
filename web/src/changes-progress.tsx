// DIF-16。「変更の確認」で、変える前と後のコードを解析している間の進み具合
import { Estimate, Step } from "./analysis-progress";
import type { StepState } from "./analysis-progress";
import { stageLabels } from "./analysis-stages";
import type { ChangesProgress } from "./api-types";
import { analyzingText } from "./changes-texts";

// 解析する順
const sides = [
  { id: "before", label: "変える前のコード" },
  { id: "after", label: "変えた後のコード" },
];

const waitingText = "ほかの解析が終わるのを待っています";

// 前の側から解析する。last なら、もう片側は済んでいる
function stateOf(side: string, { end, last, stage }: ChangesProgress): StepState {
  if (side === end) {
    return stage === "waiting" ? "waiting" : "running";
  }
  return last || side === "before" ? "done" : "waiting";
}

function stageText(stage: string) {
  const current = stageLabels.findIndex(({ id }) => id === stage);
  return current === -1 ? waitingText : `${stageLabels[current]?.label}（${current + 1}/${stageLabels.length}）`;
}

function sideText(side: string, progress: ChangesProgress) {
  if (side === progress.end) {
    return stageText(progress.stage);
  }
  return stateOf(side, progress) === "done" ? "済み" : "待っています";
}

export function ChangesAnalyzing({ progress }: { progress: ChangesProgress }) {
  const running = sides.find(({ id }) => id === progress.end);
  const stage = stageLabels.find(({ id }) => id === progress.stage);
  return (
    <div className="changes-analyzing">
      <div className="analyzing-card">
        <Estimate percent={progress.percent} remaining={progress.remaining || undefined} />
        <ol className="analyzing-stages" aria-label="変える前と後のコードの解析">
          {sides.map(({ id, label }) => (
            <Step key={id} label={label} state={stateOf(id, progress)} text={sideText(id, progress)} />
          ))}
        </ol>
      </div>
      <p className="analyzing-note">{analyzingText}</p>
      {/* 「解析しています」と同じく、段階が進んだときだけ、支援技術に 1 行で知らせる */}
      <output className="visually-hidden">
        {stage === undefined ? waitingText : `${running?.label}：${stage.label}`}
      </output>
    </div>
  );
}
