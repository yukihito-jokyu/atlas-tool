// 注意するファイルの左のコードと、表の下の「できること」（画面案 Fin-Hotspot）
import { useRef, useState } from "react";

import type { CodeResponse, HotspotItem } from "./api-types";
import { CodeView } from "./code-view";
import { fetchCode } from "./api";
import { CodeState } from "./file-code";
import { HotspotActions } from "./hotspot-actions";
import { useLoaded } from "./loaded";
import { graphHref, useScreenParam } from "./screens";

function showCode(code: CodeResponse, file: string) {
  // 解析の後に書き換えたファイルでは、行がずれて別の名前に付くので、印を出さない
  const uses = code.changed ? [] : (code.uses ?? []);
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
      uses={uses}
      foot={
        <p className="hotspot-code-foot">
          {uses.length > 0 && <span>右の印は、その名前を使っているファイルの数です。</span>}
          <a href={graphHref({ unit: "file", file })}>つながりで見る</a>
        </p>
      }
    />
  );
}

// 選んだファイルが変わると、部品ごと作り直すので、file は変わらない
function loadOf(project: string, file: string) {
  return async () => await fetchCode(project, file);
}

// 「できること」は、使われていない関数をコードの答えから引くので、コードを 1 度だけ読み、両方に渡す。
// 読む間と読めないときは、できることの数が後から変わらないよう、出さない
export function HotspotSelected({ hotspot }: { hotspot: HotspotItem }) {
  const [project] = useScreenParam("project", "", () => true);
  // 「もう一度読み込む」では、新しい load に替え、useLoaded に読み直させる
  const [load, setLoad] = useState(() => loadOf(project, hotspot.path));
  const [attempt, setAttempt] = useState(0);
  const state = useLoaded(load);
  // 読み直すとボタンが消えるので、フォーカスを外側に預けて BODY に落とさない（ReloadableWith と同じ）
  const holder = useRef<HTMLDivElement>(null);

  function retry() {
    holder.current?.focus();
    setLoad(() => loadOf(project, hotspot.path));
    setAttempt((count) => count + 1);
  }

  return (
    <>
      {state.kind === "done" && typeof state.value !== "string" && (
        <HotspotActions hotspot={hotspot} code={state.value} />
      )}
      <div ref={holder} className="hotspot-code reload-holder" tabIndex={-1}>
        <CodeState state={state} file={hotspot.path} show={showCode} onRetry={retry} focusRetry={attempt > 0} />
      </div>
    </>
  );
}
