// DIF-04。選んだファイルの差分。画面案 Fin-Diff の左の下
import { useCallback, useMemo } from "react";
import type { CSSProperties } from "react";

import { fetchFileDiff } from "./api";
import type { ComparedCommits } from "./api";
import type { ChangedFileItem, ChangedFunction, CodeToken, FileDiffResponse } from "./api-types";
import { worktreeMoved } from "./changes-failures";
import { rulerOf } from "./code-ruler";
import { marksLineEnds, namesByLine, notesOf, rowsOf, splitName, textOf } from "./diff-rows";
import type { DiffRow } from "./diff-rows";
import { useLoaded } from "./loaded";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";
import { useWindow } from "./virtual-rows";

// code-view.css の .code-line と同じ高さ
const lineHeight = 22;
const overscan = 8;

const signs: Record<string, { sign: string; said: string }> = {
  added: { sign: "+", said: "足した行、" },
  deleted: { sign: "−", said: "消した行、変える前の " },
};

function Tokens({ tokens, name }: { tokens: CodeToken[]; name: string | undefined }) {
  return tokens.map(({ text, kind }, i) => {
    const split = i === 0 && kind === "" ? splitName(text, name) : null;
    if (split !== null) {
      return (
        <span key="name">
          {split.before}
          <b>{split.name}</b>
          {split.after}
        </span>
      );
    }
    return kind === "" ? (
      text
    ) : (
      // 行の中の部分は並び替わらないので、順番で見分ける
      // oxlint-disable-next-line react/no-array-index-key
      <span key={i} className={`code-${kind}`}>
        {text}
      </span>
    );
  });
}

function RowContent({ row, name, marksCR }: { row: DiffRow; name: string | undefined; marksCR: boolean }) {
  if ("gap" in row) {
    return <span className="diff-between">変わっていない {row.gap.toLocaleString()} 行</span>;
  }
  if ("omitted" in row) {
    return <span className="diff-between">残りの {row.omitted.toLocaleString()} 行は出していません</span>;
  }
  const { line, n } = row;
  const { sign, said } = signs[line.kind] ?? { sign: "", said: "" };
  return (
    <>
      <span className="code-number" aria-hidden="true">
        {n}
      </span>
      <span className="diff-sign" aria-hidden="true">
        {sign}
      </span>
      <span className="visually-hidden">{`${said}${n} 行目 `}</span>
      <span className="code-text">
        <Tokens tokens={line.tokens ?? []} name={name} />
      </span>
      {line.cut !== undefined && <span className="diff-mark">… 残り {line.cut.toLocaleString()} バイト</span>}
      {marksCR && line.cr && line.kind !== "same" && <span className="diff-mark">改行は CRLF</span>}
      {line.noNewline && <span className="diff-mark">終わりに改行なし</span>}
    </>
  );
}

function Rows({ rows, functions }: { rows: DiffRow[]; functions: ChangedFunction[] }) {
  const { setElement, first, last, onScroll } = useWindow(rows.length, lineHeight, overscan);
  const ruler = useMemo(() => rulerOf(rows.flatMap((row) => ("line" in row ? [textOf(row.line)] : []))), [rows]);
  const marksCR = useMemo(() => marksLineEnds(rows), [rows]);
  const digits = useMemo(() => {
    let most = 1;
    for (const row of rows) {
      most = "line" in row ? Math.max(most, row.n) : most;
    }
    return String(most).length;
  }, [rows]);
  const { news, olds } = useMemo(() => namesByLine(functions), [functions]);
  const nameOf = (row: DiffRow) => ("line" in row ? (row.line.kind === "deleted" ? olds : news).get(row.n) : undefined);
  const shown = Array.from({ length: Math.max(0, last - first) }, (_, i) => first + i);
  const sizerStyle: CSSProperties & Record<"--code-digits", string> = {
    height: rows.length * lineHeight,
    "--code-digits": `${digits}ch`,
  };

  return (
    // 中にフォーカスできるものがないので、キーボードで送れるように Tab の順に入れる
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex, jsx-a11y/prefer-tag-over-role
    <div ref={setElement} className="code-body" role="group" aria-label="差分の行" tabIndex={0} onScroll={onScroll}>
      <div className="code-sizer diff-sizer" style={sizerStyle}>
        <div className="code-ruler" aria-hidden="true">
          {ruler}
        </div>
        <ul>
          {shown.map((i) => {
            const row = rows[i];
            return (
              row && (
                <li
                  key={i}
                  className="code-line"
                  data-kind={"line" in row ? row.line.kind : "between"}
                  aria-setsize={rows.length}
                  aria-posinset={i + 1}
                  style={{ top: i * lineHeight }}
                >
                  <RowContent row={row} name={nameOf(row)} marksCR={marksCR} />
                </li>
              )
            );
          })}
        </ul>
      </div>
    </div>
  );
}

function Loaded({
  file,
  diff,
  functions,
}: {
  file: ChangedFileItem;
  diff: FileDiffResponse;
  functions: ChangedFunction[];
}) {
  const rows = useMemo(() => rowsOf(diff), [diff]);
  const notes = notesOf(file, diff, rows.filter((row) => "line" in row).length);
  return (
    <>
      {notes.length > 0 && (
        <ul className="diff-notes" aria-label="差分について">
          {notes.map((note) => (
            <li key={note}>{note}</li>
          ))}
        </ul>
      )}
      {rows.length > 0 && <Rows rows={rows} functions={functions} />}
    </>
  );
}

export function Missing({ path }: { path: string }) {
  return (
    <StateView
      kind="empty"
      title={`${path} は、この変更にありません`}
      description="名前が違うか、変更から外れました。上の一覧から選んでください。"
    />
  );
}

type FileDiffProps = Retry &
  ComparedCommits & {
    project: string;
    file: ChangedFileItem;
    functions: ChangedFunction[];
  };

export function FileDiff({ project, file, functions, onRetry, focusRetry, ...commits }: FileDiffProps) {
  const { path } = file;
  const { baseCommit, headCommit, worktree } = commits;
  const load = useCallback(
    async () => await fetchFileDiff(project, { baseCommit, headCommit, worktree }, path),
    [project, baseCommit, headCommit, worktree, path],
  );
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="差分を読み込んでいます">
        <span className="code-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="差分を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (state.value === null) {
    return <Missing path={path} />;
  }
  if (state.value.problem) {
    return <StateView kind="empty" {...worktreeMoved} />;
  }
  return <Loaded file={file} diff={state.value} functions={functions} />;
}
