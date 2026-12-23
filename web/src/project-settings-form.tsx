import { useId, useRef, useState } from "react";

import { isFromURL } from "./api";
import type { ProjectItem, ProjectSettings } from "./api-types";
import { ChoiceMenu } from "./choice-menu";
import { splitFolders } from "./folders";
import { RemoveDialog } from "./project-actions";
import { depths, periods } from "./project-defaults";
import { screenHref } from "./screens";
import { saveSettings } from "./settings-api";
import { showToast } from "./toast";

function useSaved(project: string, saved: ProjectSettings) {
  const [settings, setSettings] = useState(saved);
  const [failed, setFailed] = useState(false);
  // 続けて変えても、後に変えた設定が残るよう、送るのを 1 つずつにする
  const queue = useRef(Promise.resolve());

  function save(next: ProjectSettings) {
    setSettings(next);
    const previous = queue.current;
    queue.current = (async () => {
      await previous;
      try {
        await saveSettings(project, next);
        setFailed(false);
        showToast("保存しました。解析しないフォルダとテストは、次に解析したときに効きます");
      } catch {
        setFailed(true);
      }
    })();
  }

  return { settings, failed, save };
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

export function SettingsForm({ settings: saved, item }: { settings: ProjectSettings; item: ProjectItem }) {
  const { settings, failed, save } = useSaved(item.name, saved);
  const id = useId();
  const skip = settings.skip ?? [];

  function saveSkip(value: string) {
    const next = splitFolders(value);
    if (next.join(",") !== skip.join(",")) {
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
        <form
          className="project-settings-skip"
          onSubmit={(event) => {
            event.preventDefault();
            saveSkip(String(new FormData(event.currentTarget).get("skip")));
          }}
        >
          <label htmlFor={`${id}-skip`}>解析しないフォルダ</label>
          <input
            id={`${id}-skip`}
            name="skip"
            defaultValue={skip.join(", ")}
            aria-describedby={`${id}-skip-note`}
            onBlur={(event) => saveSkip(event.currentTarget.value)}
          />
          <span id={`${id}-skip-note`} className="settings-note">
            カンマで区切ります
          </span>
        </form>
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
            保存できませんでした。atlas が動いているかを確かめてください。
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
