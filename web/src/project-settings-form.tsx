import { useId, useRef, useState } from "react";

import { isFromURL } from "./api";
import type { ProjectItem, ProjectSettings } from "./api-types";
import { ChoiceMenu } from "./choice-menu";
import { splitFolders } from "./folders";
import { RemoveDialog } from "./project-actions";
import { depths, periods } from "./project-defaults";
import { screenHref } from "./screens";
import { BadBranchError, saveSettings } from "./settings-api";
import { showToast } from "./toast";

function useSaved(project: string, saved: ProjectSettings) {
  const [settings, setSettings] = useState(saved);
  const [problem, setProblem] = useState<"badBranch" | "unsaved" | null>(null);

  async function send(next: ProjectSettings) {
    try {
      await saveSettings(project, next);
      setProblem(null);
      showToast("保存しました。ブランチ、解析しないフォルダ、テストは、次に解析したときに効きます");
    } catch (error) {
      setProblem(error instanceof BadBranchError ? "badBranch" : "unsaved");
    }
  }

  function save(next: ProjectSettings) {
    setSettings(next);
    void send(next);
  }

  return { settings, problem, save };
}

function RemoveCard({ item }: { item: ProjectItem }) {
  const [removing, setRemoving] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);

  return (
    <section className="settings-card project-settings-remove" aria-label="一覧から外す">
      <span className="project-settings-name">
        一覧から外す
        <br />
        <span className="settings-note">
          {isFromURL(item.location)
            ? "解析結果と確認した印と、取得したリポジトリの写しを消します。GitHub のリポジトリは消えません"
            : "解析結果と確認した印を消します。リポジトリのフォルダは消えません"}
        </span>
      </span>
      <button
        ref={buttonRef}
        type="button"
        className="project-settings-remove-button"
        onClick={() => setRemoving(true)}
      >
        一覧から外す
      </button>
      {removing && (
        <RemoveDialog
          project={item}
          onRemoved={() => globalThis.location.assign(screenHref("projects"))}
          onClose={() => {
            setRemoving(false);
            buttonRef.current?.focus();
          }}
        />
      )}
    </section>
  );
}

// 欄で Enter を押したときと、欄を離れたときに保存する
function TextSetting({
  label,
  name,
  note,
  value,
  onSave,
}: {
  label: string;
  name: string;
  note: string;
  value: string;
  onSave: (value: string) => void;
}) {
  const id = useId();
  return (
    <form
      className="project-settings-text"
      onSubmit={(event) => {
        event.preventDefault();
        onSave(String(new FormData(event.currentTarget).get(name)));
      }}
    >
      <label htmlFor={`${id}-input`}>{label}</label>
      <input
        id={`${id}-input`}
        name={name}
        defaultValue={value}
        aria-describedby={`${id}-note`}
        onBlur={(event) => onSave(event.currentTarget.value)}
      />
      <span id={`${id}-note`} className="settings-note">
        {note}
      </span>
    </form>
  );
}

export function SettingsForm({ settings: saved, item }: { settings: ProjectSettings; item: ProjectItem }) {
  const { settings, problem, save } = useSaved(item.name, saved);
  const failed = problem !== null;
  const id = useId();
  const skip = settings.skip ?? [];

  function saveBranch(value: string) {
    const next = value.trim();
    // 保存できなかったときは、同じ値でも送り直す
    if (failed || next !== settings.branch) {
      save({ ...settings, branch: next });
    }
  }

  function saveSkip(value: string) {
    const next = splitFolders(value);
    // 保存できなかったときは、同じ値でも送り直す
    if (failed || next.join(",") !== skip.join(",")) {
      save({ ...settings, skip: next });
    }
  }

  return (
    <>
      <section className="settings-card" aria-labelledby={`${id}-head`}>
        <div className="project-settings-title">
          <h2 id={`${id}-head`}>解析</h2>
          <span className="settings-note">{item.name}</span>
        </div>
        <TextSetting
          label="解析するブランチ"
          name="branch"
          note={
            isFromURL(item.location)
              ? "空なら、追加したときに取得したブランチを解析します"
              : "空なら、作業中のフォルダをそのまま解析します"
          }
          value={settings.branch}
          onSave={saveBranch}
        />
        <TextSetting
          label="解析しないフォルダ"
          name="skip"
          note="カンマで区切ります"
          value={skip.join(", ")}
          onSave={saveSkip}
        />
        <label className="project-settings-row">
          <span className="project-settings-name">
            テストも解析する
            <br />
            <span className="settings-note">テストから呼んでいる関数も、つながりに出します</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            aria-checked={settings.tests}
            className="project-settings-switch"
            checked={settings.tests}
            onChange={(event) => save({ ...settings, tests: event.currentTarget.checked })}
          />
        </label>
        <div className="project-settings-row">
          <span className="project-settings-name">たどる深さの初めの値</span>
          <ChoiceMenu
            name="たどる深さの初めの値"
            choices={depths}
            value={settings.depth}
            onChoose={(depth) => save({ ...settings, depth })}
          />
        </div>
        <div className="project-settings-row">
          <span className="project-settings-name">注意するファイルの期間</span>
          <ChoiceMenu
            name="注意するファイルの期間"
            choices={periods}
            value={settings.period}
            onChoose={(period) => save({ ...settings, period })}
          />
        </div>
        {failed && (
          <p className="project-settings-problem" role="alert">
            {problem === "badBranch"
              ? "保存できませんでした。ブランチの名前に使えない文字か書き方があります。"
              : "保存できませんでした。atlas が動いているかを確かめてください。"}
          </p>
        )}
      </section>
      <RemoveCard item={item} />
      <a className="project-settings-link" href={screenHref("settings")}>
        表示の明暗は、全体の設定で変えます
      </a>
    </>
  );
}
