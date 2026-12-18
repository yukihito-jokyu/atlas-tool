import type { ReactNode } from "react";

import {
  ChevronIcon,
  DiffIcon,
  EntryIcon,
  GraphIcon,
  HotspotIcon,
  LogoIcon,
  ProjectSettingsIcon,
  RulesIcon,
  SearchIcon,
  SettingsIcon,
  TourIcon,
} from "./icons";
import { screenHref, screenTitles } from "./screens";
import type { ScreenId } from "./screens";

// プロジェクトの API ができるまでの仮の値。画面案と同じものを出す
const placeholderProject = { name: "shop-api", language: "Go 1.23" };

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

function ProjectHeader() {
  return (
    <header className="header">
      <a className="logo" href={screenHref("projects")} aria-label="プロジェクトの一覧へ">
        <Logo />
      </a>
      <a className="project-button" href={screenHref("project-menu")}>
        {placeholderProject.name}
        <span className="project-language">{placeholderProject.language}</span>
        <ChevronIcon />
      </a>
      <a className="search" href={screenHref("search")} aria-label="ファイルや関数を探す">
        <SearchIcon />
        <span>ファイルや関数を探す</span>
      </a>
      <a className="analyze" href={screenHref("analyzing")}>
        解析する
      </a>
    </header>
  );
}

function Menu({ current }: { current: ScreenId }) {
  return (
    <nav className="menu" aria-label="機能">
      {menuItems.map(({ id, icon }) => (
        <a
          key={id}
          className="menu-item"
          href={screenHref(id)}
          aria-label={screenTitles[id]}
          title={screenTitles[id]}
          aria-current={id === current ? "page" : undefined}
          // 今いる画面へ移り直すと、href に条件がないので、選んでいた条件が消える。修飾キー付きは新しいタブで開くので止めない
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
