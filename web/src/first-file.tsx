import { useCallback, useEffect } from "react";

import { fetchFiles } from "./api";
import type { FileItem } from "./api-types";
import { useLoaded } from "./loaded";
import { rememberedFile } from "./remembered-file";
import { replaceScreenParams } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

const notChosen = (
  <StateView
    kind="empty"
    title="ファイルを選んでいません"
    description="左のファイルの一覧からファイルを選ぶと、使っている側と使われる側を図に出します。"
  />
);

function choose(project: string, { files, mostUsed }: { files: FileItem[]; mostUsed: string }) {
  const remembered = rememberedFile(project);
  return files.some(({ path }) => path === remembered) ? remembered : mostUsed;
}

// URL にファイルがないときに、前に選んでいたファイルを、解析し直して無くなっていれば最も使われているファイルを選ぶ
export function FirstFile({ project, onRetry, focusRetry }: Retry & { project: string }) {
  const load = useCallback(async () => await fetchFiles(project), [project]);
  const state = useLoaded(load);
  const chosen = state.kind === "done" && state.value !== null ? choose(project, state.value) : "";

  useEffect(() => {
    if (chosen !== "") {
      replaceScreenParams({ file: chosen });
    }
  }, [chosen]);

  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="ファイルの一覧を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (state.kind === "done" && chosen === "") {
    return notChosen;
  }
  return (
    <StateView kind="loading" label="ファイルの図を読み込んでいます">
      <span className="map-skeleton" />
    </StateView>
  );
}
