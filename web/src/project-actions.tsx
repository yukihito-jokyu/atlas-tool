import { useEffect, useId, useRef, useState } from "react";

import { startAnalysis } from "./analysis-api";
import { isFromURL, removeProject } from "./api";
import type { ProjectItem } from "./api-types";
import { MoreIcon } from "./icons";
import { useMenuButton } from "./menu-button";
import { forgetReadFiles } from "./read-files";
import { screenHref, screenTitles } from "./screens";

export type RowActions = {
  // 外せたら、一覧から除く
  onRemoved: (name: string) => void;
  onProblem: (problem: string) => void;
};

// PRJ-10
export function RowMenu({
  project,
  onRemove,
  onProblem,
}: { project: ProjectItem; onRemove: () => void } & Pick<RowActions, "onProblem">) {
  const menu = useMenuButton();
  const label = `${project.name} の操作`;

  async function analyze() {
    menu.dismiss();
    try {
      // 登録が消えていれば、「解析しています」がないことを文で出す
      await startAnalysis(project.name);
      globalThis.location.assign(screenHref("analyzing", { project: project.name }));
    } catch {
      onProblem(`${project.name} の解析を始められませんでした`);
    }
  }

  return (
    <span className="project-more-wrap">
      <button type="button" className="project-more" aria-label={label} {...menu.buttonProps}>
        <MoreIcon />
      </button>
      {menu.isOpen && (
        <div className="project-menu" aria-label={label} {...menu.menuProps}>
          <button type="button" role="menuitem" className="project-menu-item" onClick={() => void analyze()}>
            もう一度解析する
          </button>
          <a
            role="menuitem"
            className="project-menu-item"
            href={screenHref("project-settings", { project: project.name })}
          >
            {screenTitles["project-settings"]}
          </a>
          <button
            type="button"
            role="menuitem"
            className="project-menu-item"
            onClick={() => {
              menu.dismiss();
              onRemove();
            }}
          >
            一覧から外す
            <span className="project-menu-hint">
              {isFromURL(project.location) ? "GitHub のリポジトリは消えません" : "リポジトリのフォルダは消えません"}
            </span>
          </button>
        </div>
      )}
    </span>
  );
}

// 9 章 Q2 の案。確認した印も消えるので、外す前に 1 回確かめる
export function RemoveDialog({
  project,
  onClose,
  onRemoved,
}: { project: ProjectItem; onClose: () => void } & Pick<RowActions, "onRemoved">) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [remove, setRemove] = useState<"idle" | "removing" | "error">("idle");
  const fromURL = isFromURL(project.location);

  useEffect(() => {
    dialogRef.current?.showModal();
  }, []);

  async function confirm() {
    setRemove("removing");
    try {
      await removeProject(project.name);
      forgetReadFiles(project.name);
      onRemoved(project.name);
    } catch {
      setRemove("error");
    }
  }

  return (
    // Esc で閉じたときも、キャンセルと同じく close が届く
    <dialog ref={dialogRef} className="confirm" aria-labelledby={titleId} onClose={onClose}>
      <h2 id={titleId}>{project.name} を一覧から外しますか</h2>
      <p>
        {fromURL
          ? "解析結果と確認した印と、GitHub から取得したリポジトリの写しを消します。GitHub のリポジトリは消えません。"
          : "解析結果と確認した印を消します。リポジトリのフォルダは消えません。"}
      </p>
      {project.state === "analyzing" && <p>解析をやめてから外します。</p>}
      {remove === "error" && (
        <p role="alert" className="confirm-problem">
          一覧から外せませんでした。atlas が動いているかを確かめてください。
        </p>
      )}
      <div className="confirm-actions">
        {/* 消すほうを誤って押さないよう、キャンセルを先に置き、showModal が最初にフォーカスするようにする */}
        <button type="button" className="confirm-cancel" onClick={() => dialogRef.current?.close()}>
          キャンセル
        </button>
        <button
          type="button"
          className="confirm-remove"
          disabled={remove === "removing"}
          onClick={() => void confirm()}
        >
          一覧から外す
        </button>
      </div>
    </dialog>
  );
}
