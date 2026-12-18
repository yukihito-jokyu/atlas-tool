import { useEffect, useId, useRef, useState } from "react";

import { fetchProjects } from "./api";
import type { ProjectItem } from "./api-types";
import { NoProjectFrame } from "./frame";
import { StartIcon } from "./icons";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { RemoveDialog, RowMenu } from "./project-actions";
import type { RowActions } from "./project-actions";
import { screenHref } from "./screens";
import { formatTime } from "./time";
import type { ScreenId } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

const states = {
  analyzed: { label: "解析済み", action: "開く", screen: "graph" },
  analyzing: { label: "解析中", action: "様子を見る", screen: "analyzing" },
  failed: { label: "失敗", action: "理由を見る", screen: "analyze-error" },
  // NAV-04。解析していないプロジェクトは、開くと解析する
  notAnalyzed: { label: "未解析", action: "開く", screen: "analyzing" },
} satisfies Record<string, { label: string; action: string; screen: ScreenId }>;

type ProjectState = keyof typeof states;
type Project = ProjectItem & { state: ProjectState };

// 知らない状態は、押す先を決められないので、読み込めなかったことにする
async function loadProjects(): Promise<Project[]> {
  const projects = await fetchProjects();
  if (!projects.every((project): project is Project => Object.hasOwn(states, project.state))) {
    throw new Error("GET /api/projects: unknown state");
  }
  return projects;
}

function Summary({ project }: { project: Project }) {
  if (project.finished === "") {
    return <span>まだ解析していません</span>;
  }
  const files = `${project.files.toLocaleString("ja-JP")}ファイル`;
  return (
    <>
      <span>{project.goVersion === "" ? files : `Go ${project.goVersion} · ${files}`}</span>
      <span>最終解析 {formatTime(project.finished)}</span>
    </>
  );
}

function Row({ project, onRemoved, onProblem }: { project: Project } & RowActions) {
  const nameId = useId();
  const state = states[project.state];
  const [confirming, setConfirming] = useState(false);
  const rowRef = useRef<HTMLLIElement>(null);

  return (
    <li ref={rowRef} className="project-row">
      <span className="project-name">
        <strong id={nameId}>{project.name}</strong>
        <span>{project.location}</span>
      </span>
      <span className="project-summary">
        <Summary project={project} />
      </span>
      <span className="project-state">
        <span className={`project-badge project-badge-${project.state}`}>{state.label}</span>
      </span>
      <a
        className="project-action"
        href={screenHref(state.screen, { project: project.name })}
        aria-describedby={nameId}
      >
        {state.action}
      </a>
      <RowMenu project={project} onRemove={() => setConfirming(true)} onProblem={onProblem} />
      {confirming && (
        <RemoveDialog
          project={project}
          onRemoved={onRemoved}
          onClose={() => {
            setConfirming(false);
            // 選んだ項目はメニューごと消えているので、開いた「…」へ戻す
            rowRef.current?.querySelector<HTMLElement>(".project-more")?.focus();
          }}
        />
      )}
    </li>
  );
}

function Body({ state, onRetry, focusRetry, ...actions }: Retry & RowActions & { state: Loaded<Project[]> }) {
  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="プロジェクトを読み込んでいます">
          <span className="projects-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="プロジェクトを読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      return (
        <>
          <ul className="projects-list" aria-label="プロジェクト">
            {state.value.map((project) => (
              <Row key={project.name} project={project} {...actions} />
            ))}
          </ul>
          <p className="projects-note">
            1つのリポジトリが1つのプロジェクトです。右の操作から、もう一度解析する、設定を開く、一覧から外すを選べます。
          </p>
        </>
      );
    }
  }
}

// PRJ-04。1 つもないときは、一覧の代わりにこれを出し、追加を案内する
function Start() {
  return (
    <div className="start">
      <span className="start-icon">
        <StartIcon />
      </span>
      <h1 tabIndex={-1}>ホーム</h1>
      <p>
        まだプロジェクトがありません。
        <br />
        リポジトリを追加すると、ファイルと関数のつながりを解析します。
      </p>
      <p className="start-note">今は Go に対応しています。ほかの言語は準備中です。</p>
      <a className="start-add" href={screenHref("project-add")}>
        追加する
      </a>
    </div>
  );
}

// 件数も読み込んだ結果から出すので、読み直すときは見出しから作り直す
function ProjectsPage(retry: Retry) {
  const loaded = useLoaded(loadProjects);
  // 外したものは、読み直さずに除く。読み直すと、見出しが一度消えてから出る
  const [removed, setRemoved] = useState<ReadonlySet<string>>(new Set());
  const [problem, setProblem] = useState("");
  const state: Loaded<Project[]> =
    loaded.kind === "done" ? { kind: "done", value: loaded.value.filter(({ name }) => !removed.has(name)) } : loaded;

  // 外した行と一緒にフォーカスが消えるので、見出しへ移す。0 件ならホームの見出しになる
  useEffect(() => {
    if (removed.size > 0) {
      document.querySelector<HTMLElement>("main h1")?.focus();
    }
  }, [removed]);

  const actions: RowActions = {
    onRemoved: (name) => setRemoved((names) => new Set([...names, name])),
    onProblem: setProblem,
  };

  // ホームの画面案には、全体の設定がない
  if (state.kind === "done" && state.value.length === 0) {
    return (
      <NoProjectFrame settings={false}>
        <Start />
      </NoProjectFrame>
    );
  }

  // 0 件ならホームに替わるので、読み込み中は見出しと全体の設定を出さず、出てから消えるのを防ぐ
  const loading = state.kind === "loading";
  return (
    <NoProjectFrame settings={!loading}>
      <div className="projects">
        {!loading && (
          <div className="projects-head">
            <h1 tabIndex={-1}>プロジェクト</h1>
            {state.kind === "done" && <span className="projects-count">{state.value.length}</span>}
            <a className="projects-add" href={screenHref("project-add")}>
              プロジェクトを追加
            </a>
          </div>
        )}
        {problem !== "" && (
          <p role="alert" className="projects-problem">
            {problem}
          </p>
        )}
        <Body state={state} {...retry} {...actions} />
      </div>
    </NoProjectFrame>
  );
}

export function Projects() {
  return <Reloadable view={ProjectsPage} />;
}
