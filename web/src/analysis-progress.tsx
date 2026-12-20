// 解析の進み具合の部品。「解析しています」と「変更の確認」で使う
import { StageDoneIcon, StageRunningIcon } from "./icons";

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

// 見積もれないうちは、割合も残り時間も出さない。割合だけを見積もれるときは、remaining を undefined にする
export function Estimate({ percent, remaining }: { percent: number; remaining: number | undefined }) {
  if (percent === 0) {
    return null;
  }
  return (
    <div className="analyzing-estimate">
      <div className="analyzing-estimate-text">
        <h2>{percent}%</h2>
        {remaining !== undefined && <span className="analyzing-remaining">{formatRemaining(remaining)}</span>}
      </div>
      <progress className="analyzing-bar" value={percent} max={wholePercent} aria-label="解析の進み具合" />
    </div>
  );
}

export type StepState = "waiting" | "running" | "done";

const marks = {
  waiting: <span className="analyzing-waiting-mark" aria-hidden="true" />,
  running: <StageRunningIcon />,
  done: <StageDoneIcon />,
};

// 一覧の 1 行。text は、右に出す今の様子
export function Step({ label, state, text }: { label: string; state: StepState; text: string }) {
  return (
    <li className={`analyzing-stage analyzing-stage-${state}`}>
      {marks[state]}
      <span className="analyzing-stage-name">{label}</span>
      <span className="analyzing-stage-state">{text}</span>
    </li>
  );
}
