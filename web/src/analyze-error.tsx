import { useState } from "react";

import { startAnalysis } from "./api";
import { screenHref, useScreenParam } from "./screens";
import { StateView } from "./state-view";

type Start = "idle" | "starting" | "error" | "missing";

// 理由と前回の結果は #60 で出す。それまでも、atlas を止めて終わらなかった解析を、画面から解析し直せるようにする
function Body({ project }: { project: string }) {
  const [start, setStart] = useState<Start>("idle");

  async function analyzeAgain() {
    setStart("starting");
    try {
      const analysis = await startAnalysis(project);
      if (analysis === null) {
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
    return (
      <StateView
        kind="empty"
        title="プロジェクトが見つかりません"
        description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
      />
    );
  }
  return (
    <div className="state-view">
      <h2>理由を出す画面は、まだありません</h2>
      <p>もう一度解析すると、解析の様子を出します。</p>
      <button type="button" disabled={start === "starting"} onClick={() => void analyzeAgain()}>
        もう一度解析する
      </button>
      {start === "error" && (
        <p role="alert">解析を始められませんでした。atlas が動いているかを確かめて、もう一度押してください。</p>
      )}
    </div>
  );
}

export function AnalyzeError() {
  const [project] = useScreenParam("project", "", () => true);

  return (
    <>
      <h1>解析できませんでした</h1>
      {project === "" ? (
        <StateView
          kind="empty"
          title="プロジェクトを選んでいません"
          description="プロジェクトの一覧から、失敗したプロジェクトの「理由を見る」を押してください。"
        />
      ) : (
        <Body key={project} project={project} />
      )}
    </>
  );
}
