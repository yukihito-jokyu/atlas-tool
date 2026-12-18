import { useId } from "react";

import { fetchProjects } from "./api";
import type { ProjectItem } from "./api-types";
import { NoProjectFrame } from "./frame";
import { MoreIcon, StartIcon } from "./icons";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { screenHref } from "./screens";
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

const weekdays = ["日", "月", "火", "水", "木", "金", "土"];
const timeDigits = 2;

function twoDigits(value: number) {
  return String(value).padStart(timeDigits, "0");
}

// 晴天の日付の書き方。解析した PC の時刻で出す
function formatTime(value: string) {
  const time = new Date(value);
  const date = `${time.getMonth() + 1}月${time.getDate()}日(${weekdays[time.getDay()]})`;
  return `${date} ${twoDigits(time.getHours())}:${twoDigits(time.getMinutes())}`;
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

function Row({ project }: { project: Project }) {
  const nameId = useId();
  const state = states[project.state];

  return (
    <li className="project-row">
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
      {/* PRJ-10 のメニューができるまでは、押しても何も起きない */}
      <button className="project-more" type="button" aria-label={`${project.name} の操作`}>
        <MoreIcon />
      </button>
    </li>
  );
}

function Body({ state, onRetry, focusRetry }: Retry & { state: Loaded<Project[]> }) {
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
              <Row key={project.name} project={project} />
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
      <h1>ホーム</h1>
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
  const state = useLoaded(loadProjects);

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
            <h1>プロジェクト</h1>
            {state.kind === "done" && <span className="projects-count">{state.value.length}</span>}
            <a className="projects-add" href={screenHref("project-add")}>
              プロジェクトを追加
            </a>
          </div>
        )}
        <Body state={state} {...retry} />
      </div>
    </NoProjectFrame>
  );
}

export function Projects() {
  return <Reloadable view={ProjectsPage} />;
}
