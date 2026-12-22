// 画面案 Fin-Tour。右に読む順番、左に開いたファイルのコードを出す
import { useCallback, useEffect, useState } from "react";

import { fetchTour } from "./api";
import type { CodeResponse, TourItem } from "./api-types";
import { CodeView } from "./code-view";
import { CodeOf } from "./file-code";
import { CheckIcon, InfoIcon } from "./icons";
import { useLoaded } from "./loaded";
import { useReadFiles } from "./read-files";
import type { ReadFiles } from "./read-files";
import { graphHref, replaceScreenParams, screenTitles, useScreenParam } from "./screens";
import { ReloadableWith, StateView } from "./state-view";
import type { Retry } from "./state-view";

const problems = {
  missing: {
    title: "プロジェクトが見つかりません",
    description: "一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。",
  },
  notAnalyzed: {
    title: "使える解析の結果がありません",
    description: "保存した結果を読めませんでした。ヘッダーの「解析する」で解析し直してください。",
  },
};

// 開いたファイルから別のファイルへ移ったときに、開いていたファイルを読んだとする。画面案は、開いているファイルを数えない。
// コードを出せなかったファイルは、読めていないので数えない
function useTourRead(project: string, opened: string) {
  const { read, add } = useReadFiles(project);
  const [last, setLast] = useState(opened);
  const [shown, setShown] = useState(false);
  const [left, setLeft] = useState<string | null>(null);
  if (last !== opened) {
    setLast(opened);
    setShown(false);
    setLeft(shown ? last : null);
  }
  // 保存先に送るのは、描く間でなく、描いた後にする
  useEffect(() => {
    if (left !== null) {
      add(left);
    }
  }, [left, add]);
  const onShown = useCallback(() => setShown(true), []);
  return { read, onShown };
}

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

function TourCode({ file, onShown, ...retry }: Retry & { file: string; onShown: () => void }) {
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

type StepProps = { files: TourItem[]; at: number; onSelect: (path: string) => void };

// 押したボタンが消えてフォーカスを失わないよう、コードを読む間も出したままにし、端では押せないことだけを示す
function StepBar({ files, at, onSelect }: StepProps) {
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

function ReadProblem({ read }: { read: ReadFiles }) {
  if (read.kind === "unreadable") {
    return (
      <p className="tour-read-failed" role="alert">
        読んだ印を読み込めませんでした。atlas が動いているかを確かめて、開き直してください。
      </p>
    );
  }
  if (read.kind === "read" && read.failed) {
    return (
      <p className="tour-read-failed" role="alert">
        読んだ印を保存できなかったので、保存してある印に戻しました。もう一度そのファイルを開いてから移ってください。
      </p>
    );
  }
  return null;
}

const noFiles: ReadonlySet<string> = new Set();

function TourList({ project, files, at, read: found, onSelect }: StepProps & { project: string; read: ReadFiles }) {
  const read = found.kind === "read" ? found.files : noFiles;
  // 解析し直して順番から外れたファイルは数えない
  const readCount = files.filter(({ path }) => read.has(path)).length;
  return (
    <section className="tour-card" aria-labelledby="tour-list-title">
      <div className="tour-card-head">
        <h2 id="tour-list-title">{project} を読む順番</h2>
        <span className="tour-count">
          {files.length.toLocaleString()}ファイル
          {found.kind === "read" && (
            <>
              {" "}
              · 読んだ {readCount.toLocaleString()} / {files.length.toLocaleString()}
            </>
          )}
        </span>
      </div>
      <ReadProblem read={found} />
      <ol className="tour-files">
        {files.map(({ path, reason }, i) => {
          const isCurrent = i === at;
          const isRead = read.has(path);
          return (
            <li key={path}>
              <button
                type="button"
                aria-current={isCurrent ? "step" : undefined}
                data-read={isRead || undefined}
                onClick={() => onSelect(path)}
              >
                <span className="tour-mark">
                  {isRead && !isCurrent ? (
                    <>
                      <CheckIcon />
                      <span className="visually-hidden">{i + 1}</span>
                    </>
                  ) : (
                    i + 1
                  )}
                </span>
                <span className="tour-file">
                  <b>{path}</b>
                  <span className="tour-reason">{reason}</span>
                </span>
                {isRead && <span className="tour-read">読んだ</span>}
              </button>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

function Loaded({ project, files }: { project: string; files: TourItem[] }) {
  const [file, setFile] = useScreenParam("file", "", () => true);
  // NAV-03。URL のファイルが順番にないときは、初めの値として、1 番目のファイルを開く
  const found = files.findIndex(({ path }) => path === file);
  const at = Math.max(found, 0);
  const selected = files[at]?.path ?? "";
  const { read, onShown } = useTourRead(project, selected);

  useEffect(() => {
    if (selected !== file) {
      replaceScreenParams({ file: selected });
    }
  }, [selected, file]);

  if (files.length === 0) {
    return (
      <StateView
        kind="empty"
        title="読む順番に並べるファイルはありません"
        description="解析の結果に、テスト以外の Go のファイルがありません。"
      />
    );
  }
  return (
    <>
      <TourList project={project} files={files} at={at} read={read} onSelect={setFile} />
      <p className="tour-note">
        <InfoIcon />
        <span>
          入口から呼ばれる順にたどり、多くの場所から使われるファイルを先に置いています。行を押すとそのファイルに移ります。
        </span>
      </p>
      <div className="tour-code">
        <ReloadableWith key={selected} view={TourCode} args={{ file: selected, onShown }} />
        <StepBar files={files} at={at} onSelect={setFile} />
      </div>
    </>
  );
}

function Body({ project, onRetry, focusRetry }: Retry & { project: string }) {
  const load = useCallback(async () => await fetchTour(project), [project]);
  const state = useLoaded(load);

  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="読む順番を読み込んでいます">
        <span className="overview-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="読む順番を読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。続くときは、atlas を起動した端末の記録に理由があります。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (typeof state.value === "string") {
    return <StateView kind="empty" {...problems[state.value]} />;
  }
  return <Loaded key={project} project={project} files={state.value.files ?? []} />;
}

export function Tour({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);

  return (
    <section className="tour" aria-labelledby="tour-title">
      <h1 id="tour-title">{screenTitles.tour}</h1>
      <Body project={project} onRetry={onRetry} focusRetry={focusRetry} />
    </section>
  );
}
