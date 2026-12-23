import { useEffect, useState } from "react";
import type { ReactNode } from "react";

import { startAnalysis } from "./analysis-api";
import { fetchProjects } from "./api";

import type { ProjectItem } from "./api-types";
import {
  DiffIcon,
  EntryIcon,
  GraphIcon,
  HotspotIcon,
  LogoIcon,
  ProjectSettingsIcon,
  RulesIcon,
  SettingsIcon,
  TourIcon,
} from "./icons";
import { ProjectSwitch } from "./project-switch";
import { screenHref, screenTitles, useScreenParam } from "./screens";
import type { ScreenId } from "./screens";
import { Search } from "./search";
import { onSettingsSaved } from "./settings-api";
import { formatTime } from "./time";

const menuItems: Array<{ id: ScreenId; icon: ReactNode }> = [
  { id: "graph", icon: <GraphIcon /> },
  { id: "diff", icon: <DiffIcon /> },
  { id: "entry", icon: <EntryIcon /> },
  { id: "hotspot", icon: <HotspotIcon /> },
  { id: "tour", icon: <TourIcon /> },
  { id: "rules", icon: <RulesIcon /> },
  { id: "project-settings", icon: <ProjectSettingsIcon /> },
];

function Logo() {
  return (
    <>
      <span className="logo-mark">
        <LogoIcon />
      </span>
      <span className="logo-name">atlas-tool</span>
    </>
  );
}

// ヘッダーの名前の Go の版、最終解析の時刻、プロジェクトを選ぶメニューは、この一覧から読む。
// 一覧の API は、解析中も失敗も、保存した結果が終わった時刻を返す。
// ヘッダーは画面を移っても描き直されないので、解析が終わって「つながり」へ移ったときのように、画面が変わるたびに読み直す。
// 一覧は保存したすべての結果を読むので、深さのような画面の中の条件が変わっただけでは読み直さない
function useProjects(project: string) {
  const [read, setRead] = useState<{ project: string; projects: ProjectItem[] | null }>({
    project: "",
    projects: null,
  });

  useEffect(() => {
    let stopped = false;
    let latest = 0;

    async function load(afterSave = false) {
      latest += 1;
      const mine = latest;
      try {
        const projects = await fetchProjects();
        // 先に頼んだ古い答えが後から届いても、新しい一覧を戻さない
        if (!stopped && mine === latest) {
          setRead({ project, projects });
        }
      } catch {
        // 読めなくても画面は使えるので、版と時刻を出さずにおく。保存しただけでは結果は変わらないので、保存の後は前の一覧のまま出す
        if (!stopped && mine === latest && !afterSave) {
          setRead({ project, projects: null });
        }
      }
    }
    const screenOf = () => globalThis.location.hash.split("?")[0];
    let screen = screenOf();
    function reload() {
      if (screenOf() !== screen) {
        screen = screenOf();
        void load();
      }
    }
    void load();
    globalThis.addEventListener("hashchange", reload);
    const stopListening = onSettingsSaved((saved) => {
      if (saved === project) {
        void load(true);
      }
    });

    return () => {
      stopped = true;
      globalThis.removeEventListener("hashchange", reload);
      stopListening();
    };
  }, [project]);

  return read.project === project ? read.projects : null;
}

// PRJ-17。解析中なら、POST は新しく始めずに動いている解析を返すので、そのまま「解析しています」へ移る
function AnalyzeButton({ project }: { project: string }) {
  const [start, setStart] = useState<"idle" | "starting" | "error">("idle");

  async function analyze() {
    setStart("starting");
    try {
      // 登録が消えていれば、「解析しています」がないことを文で出す
      await startAnalysis(project);
      setStart("idle");
      globalThis.location.assign(screenHref("analyzing", { project }));
    } catch {
      setStart("error");
    }
  }

  return (
    <>
      {start === "error" && <p role="alert">解析を始められませんでした</p>}
      <button type="button" className="analyze" disabled={start === "starting"} onClick={() => void analyze()}>
        解析する
      </button>
    </>
  );
}

function ProjectHeader() {
  const [project] = useScreenParam("project", "", () => true);
  const projects = useProjects(project);
  const item = projects?.find(({ name }) => name === project);
  const finished = item?.finished ?? "";

  return (
    <header className="header">
      <a className="logo" href={screenHref("projects")} aria-label="プロジェクトの一覧へ">
        <Logo />
      </a>
      <ProjectSwitch project={project} projects={projects} />
      {/* 前のプロジェクトの文字、候補、読み込みの結果を引き継がない */}
      <Search key={project} project={project} />
      <div className="header-actions">
        {/* SET-05。直すのは隣の「解析する」なので、その前に出す */}
        {/* 後から入れた文だけが読み上げられるので、出していない間も、空の入れ物を置いておく */}
        <output className="stale-result">{item?.stale === true && "設定を変える前の結果です"}</output>
        {finished !== "" && <span className="last-analyzed">最終解析 {formatTime(finished)}</span>}
        {project === "" ? (
          // プロジェクトを選んでいなければ、「解析しています」が一覧から開くよう案内する
          <a className="analyze" href={screenHref("analyzing")}>
            解析する
          </a>
        ) : (
          <AnalyzeButton key={project} project={project} />
        )}
      </div>
    </header>
  );
}

function Menu({ current }: { current: ScreenId }) {
  const [project] = useScreenParam("project", "", () => true);
  return (
    <nav className="menu" aria-label="機能">
      {menuItems.map(({ id, icon }) => (
        <a
          key={id}
          className="menu-item"
          href={screenHref(id, project === "" ? undefined : { project })}
          aria-label={screenTitles[id]}
          title={screenTitles[id]}
          aria-current={id === current ? "page" : undefined}
          // 今いる画面へ移り直すと、href にプロジェクトのほかの条件がないので、選んでいた条件が消える。修飾キー付きは新しいタブで開くので止めない
          onClick={
            id === current
              ? (event) => {
                  if (!(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)) {
                    event.preventDefault();
                  }
                }
              : undefined
          }
        >
          {icon}
        </a>
      ))}
    </nav>
  );
}

export function ProjectFrame({ current, children }: { current: ScreenId; children: ReactNode }) {
  return (
    <div className="frame">
      <ProjectHeader />
      <div className="frame-body">
        <Menu current={current} />
        <main className="frame-main">{children}</main>
      </div>
    </div>
  );
}

// プロジェクトを開いていない画面。NAV-01 のメニューは出さない
export function NoProjectFrame({ settings = true, children }: { settings?: boolean; children: ReactNode }) {
  return (
    <div className="frame">
      <header className="header">
        <span className="logo">
          <Logo />
        </span>
        {settings && (
          <a className="settings-button" href={screenHref("settings")}>
            <SettingsIcon />
            {screenTitles.settings}
          </a>
        )}
      </header>
      <main className="frame-main">{children}</main>
    </div>
  );
}
