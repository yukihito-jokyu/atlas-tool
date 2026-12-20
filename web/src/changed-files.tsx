// DIF-04。変更したファイルの一覧と、選んだファイルの差分。画面案 Fin-Diff の左側
import { useCallback } from "react";

import { fetchChangedFiles } from "./api";
import type { ChangedFileItem, ChangedFunction, ChangesResponse } from "./api-types";
import { ChangedFileList } from "./changed-file-list";
import { ChangedFunctions } from "./changed-functions";
import { failureText } from "./changes-failures";
import { FileDiff, Missing } from "./file-diff";
import { useLoaded } from "./loaded";
import { setScreenParams, useScreenParam } from "./screens";
import { ReloadableWith, StateView } from "./state-view";
import type { Retry } from "./state-view";

const noFunctions: ChangedFunction[] = [];

function FilesLoading() {
  return (
    <StateView kind="loading" label="変更したファイルを読み込んでいます">
      <span className="code-skeleton" />
    </StateView>
  );
}

function Head({ file }: { file: ChangedFileItem }) {
  const folders = file.path.split("/");
  const name = folders.pop();
  return (
    <div className="code-head">
      <h2>
        {folders.length > 0 && <span className="code-folders">{folders.join(" / ")} / </span>}
        <b>{name}</b>
      </h2>
      {!file.binary && (
        <span className="code-size">
          +{file.added.toLocaleString()} −{file.deleted.toLocaleString()}
        </span>
      )}
    </div>
  );
}

function Chosen({ project, data, file }: { project: string; data: ChangesResponse; file: ChangedFileItem }) {
  const functions = data.functions?.find((found) => found.file === file.path)?.functions ?? noFunctions;
  const { baseCommit, headCommit } = data;
  return (
    <>
      <Head file={file} />
      {/* 前のファイルの送りと、失敗の後の様子を引き継がない */}
      <ReloadableWith key={file.path} view={FileDiff} args={{ project, baseCommit, headCommit, file, functions }} />
      <ChangedFunctions file={file} functions={functions} data={data} />
    </>
  );
}

function Listed({ project, data, files }: { project: string; data: ChangesResponse; files: ChangedFileItem[] }) {
  const [chosen] = useScreenParam("file", "", () => true);
  const selected = chosen || (files[0]?.path ?? "");
  const file = files.find(({ path }) => path === selected);

  return (
    <>
      <div className="changed-list">
        <h2>変更したファイル {files.length.toLocaleString()}</h2>
        {files.length === 0 ? (
          <p>{data.base} から分かれた後に変わったファイルはありません。</p>
        ) : (
          <ChangedFileList
            files={files}
            selected={selected}
            onSelect={(path) => path !== selected && setScreenParams({ file: path })}
          />
        )}
      </div>
      {file && <Chosen project={project} data={data} file={file} />}
      {!file && selected !== "" && <Missing path={selected} />}
    </>
  );
}

function Content({ project, data, onRetry, focusRetry }: Retry & { project: string; data: ChangesResponse }) {
  const { baseCommit, headCommit } = data;
  const load = useCallback(
    async () => await fetchChangedFiles(project, { baseCommit, headCommit }),
    [project, baseCommit, headCommit],
  );
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return <FilesLoading />;
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="変更したファイルを読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  const { problem, files } = state.value;
  return problem === "" ? (
    <Listed project={project} data={data} files={files ?? []} />
  ) : (
    <StateView kind="empty" {...failureText({ ...data, problem })} />
  );
}

// data は、まだ読んでいなければ undefined。比べられないときと、同じブランチを比べたときは、右の理由だけを出す
export function ChangedFiles({ project, data }: { project: string; data: ChangesResponse | undefined }) {
  if (data !== undefined && (data.baseCommit === "" || data.branch === data.base)) {
    return null;
  }
  return (
    <section className="changes-diff" aria-label="変更の差分">
      {data === undefined ? (
        <FilesLoading />
      ) : (
        <ReloadableWith key={`${data.baseCommit} ${data.headCommit}`} view={Content} args={{ project, data }} />
      )}
    </section>
  );
}
