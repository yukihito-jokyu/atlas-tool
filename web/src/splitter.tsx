import { useRef } from "react";
import type { KeyboardEvent, PointerEvent } from "react";

const keyStep = 20;
// PointerEvent の buttons で、左のボタンか、触れている指を表すビット
const primaryButton = 1;

type SplitterProps = {
  label: string;
  controls: string;
  min: number;
  max: number;
  value: number;
  // onDrag は、動かしている間の幅。動かし終えたか取り消されたら null を渡す
  onDrag: (width: number | null) => void;
  onChange: (width: number) => void;
  onEnter: () => void;
};

// MAP-03。左の欄の右端に置く境目。WAI-ARIA の window splitter の形にする
export function Splitter({ label, controls, min, max, value, onDrag, onChange, onEnter }: SplitterProps) {
  const drag = useRef<{ offset: number; from: number; width: number }>(null);

  // 狭い窓に収めた幅で、保存した幅を書き換えないよう、変わったときだけ決める
  function change(from: number, to: number) {
    if (from !== to) {
      onChange(to);
    }
  }

  function finish(keep: boolean) {
    const ended = drag.current;
    drag.current = null;
    if (ended !== null) {
      onDrag(null);
      if (keep) {
        change(ended.from, ended.width);
      }
    }
  }

  function onPointerDown(event: PointerEvent) {
    if (event.isPrimary && event.button === 0) {
      // 欄や窓の外へ出ても、離すまで動きを受け取る
      event.currentTarget.setPointerCapture(event.pointerId);
      drag.current = { offset: value - event.clientX, from: value, width: value };
    }
  }

  function onPointerMove(event: PointerEvent) {
    if (drag.current === null || !event.isPrimary) {
      return;
    }
    // ほかのボタンを押したまま離すと、pointerup は来ず、動きとして届く
    // oxlint-disable-next-line no-bitwise
    if ((event.buttons & primaryButton) === 0) {
      finish(true);
    } else {
      const width = Math.min(Math.max(Math.round(event.clientX + drag.current.offset), min), max);
      drag.current.width = width;
      onDrag(width);
    }
  }

  function onKeyDown(event: KeyboardEvent) {
    // Alt と矢印などは、ブラウザの操作に残す
    if (event.altKey || event.ctrlKey || event.metaKey) {
      return;
    }
    const targets = new Map([
      ["ArrowLeft", Math.max(value - keyStep, min)],
      ["ArrowRight", Math.min(value + keyStep, max)],
      ["Home", min],
      ["End", max],
    ]);
    const target = targets.get(event.key);
    if (target !== undefined) {
      event.preventDefault();
      change(value, target);
    } else if (event.key === "Enter") {
      event.preventDefault();
      onEnter();
    }
  }

  return (
    <div
      // hr は、フォーカスして動かす部品としては使えない
      // oxlint-disable-next-line jsx-a11y/prefer-tag-over-role
      role="separator"
      className="splitter"
      tabIndex={0}
      aria-label={label}
      aria-controls={controls}
      aria-orientation="vertical"
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={value}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerCancel={() => finish(false)}
      onPointerUp={() => finish(true)}
      // 離した後にも来るが、そのときはもう終わっている
      onLostPointerCapture={() => finish(false)}
      onKeyDown={onKeyDown}
    />
  );
}
