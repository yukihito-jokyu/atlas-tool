import type { ProjectItem } from "./api-types";
import { CheckIcon, ChevronIcon } from "./icons";
import { useMenuButton } from "./menu-button";
import { screenHref, screenTitles } from "./screens";
import { formatTime } from "./time";

const label = "プロジェクトを選ぶ";

const unfinished: Record<string, string> = { analyzing: "解析中", failed: "失敗" };

function stateOf(project: ProjectItem) {
  if (project.finished === "") {
    return unfinished[project.state] ?? "まだ解析していません";
  }
  return `${formatTime(project.finished)} に解析`;
}

// PRJ-11。projects は、読めていないあいだと読めなかったときに null
// ヘッダーは画面を移っても作り直されないので、選んだら自分で閉じる
export function ProjectSwitch({ project, projects }: { project: string; projects: ProjectItem[] | null }) {
  const menu = useMenuButton();
  const goVersion = projects?.find(({ name }) => name === project)?.goVersion ?? "";

  return (
    <span className="switch">
      <button type="button" className="project-button" {...menu.buttonProps}>
        {project === "" ? label : project}
        {goVersion !== "" && <span className="project-language">Go {goVersion}</span>}
        <ChevronIcon />
      </button>
      {menu.isOpen && (
        <div className="project-menu switch-menu" aria-label={label} {...menu.menuProps}>
          {projects !== null && projects.length > 0 && (
            <div className="switch-projects">
              {projects.map((item) => {
                const current = item.name === project;
                return (
                  <a
                    key={item.name}
                    role="menuitem"
                    className="project-menu-item switch-item"
                    // つながりなら、NAV-04 がどの状態でも振り分ける。画面の条件は前のプロジェクトのものなので持ち越さない
                    href={screenHref("graph", { project: item.name })}
                    aria-current={current ? "true" : undefined}
                    onClick={(event) => {
                      // 今のプロジェクトへ移り直すと、画面の条件が消える。修飾キー付きは新しいタブで開くので止めない
                      if (current && !(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)) {
                        event.preventDefault();
                        menu.close();
                      } else {
                        menu.dismiss();
                      }
                    }}
                  >
                    <span className="switch-name">
                      {item.name}
                      <span className="project-menu-hint">{stateOf(item)}</span>
                    </span>
                    {current && <CheckIcon />}
                  </a>
                );
              })}
            </div>
          )}
          <a role="menuitem" className="project-menu-item" href={screenHref("projects")} onClick={menu.dismiss}>
            {screenTitles.projects}
          </a>
          <a role="menuitem" className="project-menu-item" href={screenHref("project-add")} onClick={menu.dismiss}>
            プロジェクトを追加する
          </a>
          {project !== "" && (
            <a
              role="menuitem"
              className="project-menu-item"
              href={screenHref("project-settings", { project })}
              onClick={menu.dismiss}
            >
              {screenTitles["project-settings"]}
            </a>
          )}
        </div>
      )}
    </span>
  );
}
