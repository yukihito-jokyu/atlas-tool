// 読む順番の左の欄。開いたファイルのコードと、その下の「前へ」「次へ」（#12）
import { useCallback, useEffect } from "react";

import type { CodeResponse, TourItem } from "./api-types";
import { CodeView } from "./code-view";
import { CodeOf } from "./file-code";
import { graphHref } from "./screens";
import type { Retry } from "./state-view";

function Shown({ onShown }: { onShown: () => void }) {
  useEffect(onShown, [onShown]);
  return null;
}

function showCode(code: CodeResponse, file: string) {
  return (
    <CodeView
      path={file}
      lines={code.lines ?? []}
      functions={code.functions?.length ?? 0}
      types={code.types}
      selected={null}
      line={0}
      changed={code.changed}
      // 下線の名前は、右の図で定義先を選ぶものなので、図のないこの画面では付けない
      definitions={[]}
      paramsOf={() => ({})}
      hint=""
    />
  );
}

export function TourCode({ file, onShown, ...retry }: Retry & { file: string; onShown: () => void }) {
  const show = useCallback(
    (code: CodeResponse, path: string) => (
      <>
        {showCode(code, path)}
        <Shown onShown={onShown} />
      </>
    ),
    [onShown],
  );
  return <CodeOf {...retry} file={file} show={show} />;
}

export type StepProps = { files: TourItem[]; at: number; onSelect: (path: string) => void };

// 押したボタンが消えてフォーカスを失わないよう、コードを読む間も出したままにし、端では押せないことだけを示す
export function StepBar({ files, at, onSelect }: StepProps) {
  const current = files[at];
  const move = (to: number) => {
    const file = files[to];
    if (file !== undefined) {
      onSelect(file.path);
    }
  };
  if (current === undefined) {
    return null;
  }
  return (
    <div className="tour-step">
      <span className="tour-step-text">
        {at + 1} / {files.length} · {current.reason}
      </span>
      <span className="tour-step-buttons">
        <button type="button" aria-disabled={at === 0} onClick={() => move(at - 1)}>
          前へ
        </button>
        <button type="button" aria-disabled={at === files.length - 1} onClick={() => move(at + 1)}>
          次へ
        </button>
      </span>
      <a href={graphHref({ unit: "file", file: current.path })}>つながりで見る</a>
    </div>
  );
}
