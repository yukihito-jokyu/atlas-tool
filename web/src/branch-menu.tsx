// DIF-01、DIF-02、DIF-14。画面案 Fin-BranchMenu
import { useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";

import { fetchBranches, fetchWorktreeFiles } from "./api";
import type { BranchesResponse, BranchItem } from "./api-types";
import { commitsText, lastText } from "./branch-texts";
import { CheckIcon, ChevronIcon } from "./icons";
import { useLoaded } from "./loaded";
import { useMenuButton } from "./menu-button";

// これより多いと、送らないと見えないブランチが出るので、絞り込む欄を出す
const shownAtOnce = 6;

const worktreeLabel = "作業中の変更";

type Listed = "loading" | "error" | BranchesResponse;

// 開くたびに読む。画面を開いた後に作ったブランチも選べる
function useBranches(project: string, base: string) {
  const [listed, setListed] = useState<Listed>("loading");

  useEffect(() => {
    let stopped = false;

    async function read() {
      let found: Listed = "error";
      try {
        found = (await fetchBranches(project, base)) ?? "error";
      } catch {
        found = "error";
      }
      if (!stopped) {
        setListed(found);
      }
    }
    void read();

    return () => {
      stopped = true;
    };
  }, [project, base]);

  return listed;
}

// 大きいファイルがあると時間がかかるので、数はメニューを出した後に読む。わからなければ出さない
function WorktreeItem({ project, checked, onChoose }: { project: string; checked: boolean; onChoose: () => void }) {
  const load = useCallback(async () => await fetchWorktreeFiles(project), [project]);
  const state = useLoaded(load);
  let hint = "まだコミットしていない変更";
  if (state.kind === "done" && state.value.problem === "") {
    const { files } = state.value;
    hint = files === 0 ? `${hint}はありません` : `まだコミットしていない ${files.toLocaleString()}ファイル`;
  }

  return (
    <button
      type="button"
      role="menuitem"
      className="project-menu-item switch-item"
      aria-current={checked ? "true" : undefined}
      onClick={onChoose}
    >
      <span className="switch-name">
        {worktreeLabel}
        <span className="project-menu-hint">{hint}</span>
      </span>
      {checked && <CheckIcon />}
    </button>
  );
}

type ItemsProps = {
  label: string;
  branches: BranchItem[];
  checked: string;
  hintOf: (branch: BranchItem) => string;
  onChoose: (name: string) => void;
  onPickBase?: () => void;
  base?: string;
  // メニューの上に置く、ブランチでない項目。絞り込む間は、名前が合うときだけ出す
  worktreeItem?: ReactNode;
};

function Items({ label, branches, checked, hintOf, onChoose, onPickBase, base, worktreeItem }: ItemsProps) {
  const [text, setText] = useState("");
  const ref = useRef<HTMLDivElement>(null);
  const wanted = text.trim().toLowerCase();
  const shown = branches.filter(({ name }) => name.toLowerCase().includes(wanted));

  // 読み終えたときと、比べる先の一覧に替えたときは、開いたときのフォーカスの先がまだなかった
  useEffect(() => {
    ref.current?.querySelector<HTMLElement>("input, [role=menuitem]")?.focus();
  }, []);

  return (
    <div ref={ref} className="branch-choices">
      {base === undefined && <p className="branch-note">{label}</p>}
      {branches.length > shownAtOnce && (
        <input
          type="search"
          className="branch-filter"
          aria-label="ブランチを絞り込む"
          placeholder="ブランチを絞り込む"
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            // 日本語の変換の確定と取り消し、文字の中の移動を、メニューの操作にしない
            if (event.nativeEvent.isComposing || event.key === "Home" || event.key === "End") {
              event.stopPropagation();
            }
          }}
        />
      )}
      <output className="branch-empty">
        {shown.length === 0 && (branches.length === 0 ? "ブランチがありません" : "当てはまるブランチがありません")}
      </output>
      <div role="menu" aria-label={label}>
        {worktreeItem && worktreeLabel.includes(wanted) && <div className="branch-worktree">{worktreeItem}</div>}
        <div className="branch-list">
          {shown.map((branch) => (
            <button
              key={branch.name}
              type="button"
              role="menuitem"
              className="project-menu-item switch-item"
              aria-current={branch.name === checked ? "true" : undefined}
              onClick={() => onChoose(branch.name)}
            >
              <span className="switch-name">
                {branch.name}
                <span className="project-menu-hint">{hintOf(branch)}</span>
              </span>
              {branch.name === checked && <CheckIcon />}
            </button>
          ))}
        </div>
        {onPickBase && (
          <button type="button" role="menuitem" className="project-menu-item branch-base" onClick={onPickBase}>
            比べる先: {base === "" ? "選んでいません" : base}
            <span className="project-menu-hint">押すと、比べる先のブランチを選べます</span>
          </button>
        )}
      </div>
    </div>
  );
}

// branch と base は、画面に出している名前。わからないうちは空にする。selectedBase は、URL で選んだ比べる先
type BranchMenuProps = {
  project: string;
  branch: string;
  base: string;
  selectedBase: string;
  worktree: boolean;
  onBranch: (name: string) => void;
  onBase: (name: string) => void;
  onWorktree: () => void;
};

function ToReview({
  listed,
  onPickBase,
  ...props
}: BranchMenuProps & { listed: BranchesResponse; onPickBase: () => void }) {
  const { project, branch, base, worktree, onBranch, onWorktree } = props;
  return (
    <>
      <Items
        key="branch"
        label="確かめるブランチ"
        branches={listed.branches ?? []}
        checked={worktree ? "" : branch || listed.current}
        // 比べる先がなければ、数えられない
        hintOf={listed.base === "" ? lastText : commitsText}
        onChoose={onBranch}
        onPickBase={worktree ? undefined : onPickBase}
        base={base || listed.base}
        worktreeItem={
          (listed.worktree || worktree) && <WorktreeItem project={project} checked={worktree} onChoose={onWorktree} />
        }
      />
      {worktree && <p className="branch-note">作業中の変更は、今のブランチの最後のコミットと比べます</p>}
    </>
  );
}

function Choices(props: BranchMenuProps) {
  const { project, base, selectedBase, onBase } = props;
  const listed = useBranches(project, selectedBase);
  const [picksBase, setPicksBase] = useState(false);

  if (listed === "loading") {
    return <output className="branch-note">ブランチを読み込んでいます</output>;
  }
  if (listed === "error") {
    return (
      <p className="branch-note" role="alert">
        ブランチを読み込めませんでした。atlas が動いているかを確かめて、メニューを開き直してください。
      </p>
    );
  }
  if (picksBase) {
    return (
      <Items
        key="base"
        label="比べる先のブランチ"
        branches={listed.branches ?? []}
        checked={base || listed.base}
        hintOf={lastText}
        onChoose={onBase}
      />
    );
  }
  return <ToReview {...props} listed={listed} onPickBase={() => setPicksBase(true)} />;
}

export function BranchMenu({ onBranch, onBase, onWorktree, ...shown }: BranchMenuProps) {
  const menu = useMenuButton();
  const base = shown.worktree ? "" : shown.base;
  const label = shown.worktree ? worktreeLabel : shown.branch || "ブランチを選ぶ";

  return (
    <span className="switch branch-switch">
      <button
        type="button"
        className="project-button branch-button"
        aria-label={`比べるブランチ ${label}${base === "" ? "" : ` → ${base}`}`}
        {...menu.buttonProps}
      >
        <span className="branch-names">
          {label}
          {base !== "" && <span> → {base}</span>}
        </span>
        <ChevronIcon />
      </button>
      {menu.isOpen && (
        // 絞り込む欄は role=menu の中に置けないので、role=menu は Items の中に置く
        <div {...menu.menuProps} role={undefined} className="project-menu switch-menu branch-menu">
          <Choices
            {...shown}
            onBranch={(name) => {
              menu.close();
              onBranch(name);
            }}
            onBase={(name) => {
              menu.close();
              onBase(name);
            }}
            onWorktree={() => {
              menu.close();
              onWorktree();
            }}
          />
        </div>
      )}
    </span>
  );
}
