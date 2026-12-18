import { useEffect, useId, useRef, useState } from "react";
import type { KeyboardEvent } from "react";

import { isFromURL, removeProject, startAnalysis } from "./api";
import type { ProjectItem } from "./api-types";
import { MoreIcon } from "./icons";
import { screenHref, screenTitles } from "./screens";

export type RowActions = {
  // 外せたら、一覧から除く
  onRemoved: (name: string) => void;
  onProblem: (problem: string) => void;
};

function itemsOf(menu: HTMLElement | null) {
  return [...(menu?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];
}

// PRJ-10。WAI-ARIA のメニューボタン。項目は矢印のほかに Tab でもたどれ、フォーカスがメニューの外へ出たら閉じる
export function RowMenu({
  project,
  onRemove,
  onProblem,
}: { project: ProjectItem; onRemove: () => void } & Pick<RowActions, "onProblem">) {
  const [open, setOpen] = useState<"closed" | "first" | "last">("closed");
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();
  const label = `${project.name} の操作`;

  useEffect(() => {
    if (open !== "closed") {
      const items = itemsOf(menuRef.current);
      (open === "first" ? items.at(0) : items.at(-1))?.focus();
    }
  }, [open]);

  function close() {
    setOpen("closed");
    buttonRef.current?.focus();
  }

  function onButtonKey(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(event.key === "ArrowDown" ? "first" : "last");
    }
  }

  function onMenuKey(event: KeyboardEvent) {
    const all = itemsOf(menuRef.current);
    const at = all.indexOf(document.activeElement as HTMLElement);
    const moves: Record<string, number> = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: all.length - 1 };
    const next = moves[event.key];
    if (event.key === "Escape") {
      event.preventDefault();
      close();
    } else if (next !== undefined) {
      event.preventDefault();
      all.at((next + all.length) % all.length)?.focus();
    }
  }

  async function analyze() {
    setOpen("closed");
    try {
      // 登録が消えていれば、「解析しています」がないことを文で出す
      await startAnalysis(project.name);
      globalThis.location.assign(screenHref("analyzing", { project: project.name }));
    } catch {
      onProblem(`${project.name} の解析を始められませんでした`);
    }
  }

  return (
    <span
      className="project-more-wrap"
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setOpen("closed");
        }
      }}
    >
      <button
        ref={buttonRef}
        className="project-more"
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open !== "closed"}
        aria-controls={open === "closed" ? undefined : menuId}
        onClick={() => setOpen(open === "closed" ? "first" : "closed")}
        onKeyDown={onButtonKey}
      >
        <MoreIcon />
      </button>
      {open !== "closed" && (
        <div
          ref={menuRef}
          id={menuId}
          className="project-menu"
          role="menu"
          tabIndex={-1}
          aria-label={label}
          onKeyDown={onMenuKey}
        >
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
              setOpen("closed");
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
