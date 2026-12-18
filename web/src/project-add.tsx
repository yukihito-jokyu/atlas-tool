import { useId, useRef, useState } from "react";
import type { FormEvent } from "react";

import { addProject } from "./api";
import { NoProjectFrame } from "./frame";
import { screenHref } from "./screens";

const reasons: Record<string, string> = {
  empty: "リポジトリの場所が空です。フォルダの場所を入れてください。",
  notFound: "フォルダが見つかりません。/ か ~ から始まる場所を確かめてください。",
  noGoMod: "このフォルダとその下に go.mod が見つかりません。Go のモジュールがあるフォルダを指定してください。",
  registered: "このフォルダは登録済みです。プロジェクトの一覧から開いてください。",
  url: "GitHub の URL からの追加は準備中です。今は、この端末のフォルダを指定してください。",
};

const failed = "追加できませんでした。atlas が動いているかを確かめて、もう一度押してください。";

// 場所の理由は欄の下に、atlas が答えないときは押したボタンの上に出す
type Problem = { kind: "location"; text: string } | { kind: "failed" };

const languages = [
  { name: "Go", note: "go.mod から自動で見つけます", ready: true },
  { name: "TypeScript", note: "準備中", ready: false },
  { name: "Python", note: "準備中", ready: false },
];

function Languages() {
  const titleId = useId();
  return (
    <div role="radiogroup" aria-labelledby={titleId}>
      <div id={titleId} className="add-label">
        言語
      </div>
      {languages.map(({ name, note, ready }) => (
        <label key={name} className="add-language">
          <input type="radio" name="language" value={name} defaultChecked={ready} disabled={!ready} />
          <span className="add-language-name">
            {name}
            <br />
            <span className="add-note">{note}</span>
          </span>
        </label>
      ))}
    </div>
  );
}

function splitFolders(value: string) {
  return value
    .split(",")
    .map((folder) => folder.trim())
    .filter((folder) => folder !== "");
}

export function ProjectAdd() {
  const [problem, setProblem] = useState<Problem | null>(null);
  const sending = useRef(false);
  const locationRef = useRef<HTMLInputElement>(null);
  const locationId = useId();
  const branchId = useId();
  const skipId = useId();
  const locationNoteId = useId();
  const locationErrorId = useId();
  const skipNoteId = useId();
  const branchNoteId = useId();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    // 待つ間にもう一度押されても、2 回送らない。ボタンを無効にすると、押したボタンからフォーカスが落ちる
    if (sending.current) {
      return;
    }
    const form = new FormData(event.currentTarget);
    const location = String(form.get("location")).trim();
    if (location === "") {
      setProblem({ kind: "location", text: reasons.empty ?? "" });
      locationRef.current?.focus();
      return;
    }

    sending.current = true;
    const result = await addProject({ location, skip: splitFolders(String(form.get("skip"))) }).catch(() => null);
    sending.current = false;

    if (result?.ok === true) {
      globalThis.location.hash = screenHref("projects");
      return;
    }
    const text = result === null ? undefined : reasons[result.problem];
    if (text === undefined) {
      setProblem({ kind: "failed" });
      return;
    }
    setProblem({ kind: "location", text });
    locationRef.current?.focus();
  }

  const locationError = problem?.kind === "location" ? problem.text : null;

  return (
    <NoProjectFrame settings={false}>
      <form className="add" onSubmit={(event) => void submit(event)} noValidate>
        <h1>プロジェクトを追加</h1>
        <div className="add-card">
          <div className="add-field">
            <label className="add-label" htmlFor={locationId}>
              リポジトリの場所
            </label>
            <input
              ref={locationRef}
              id={locationId}
              name="location"
              type="text"
              autoComplete="off"
              spellCheck={false}
              aria-invalid={locationError === null ? undefined : true}
              aria-describedby={locationError === null ? locationNoteId : `${locationErrorId} ${locationNoteId}`}
            />
            {locationError !== null && (
              <span id={locationErrorId} className="add-error" role="alert">
                {locationError}
              </span>
            )}
            <span id={locationNoteId} className="add-note">
              GitHub の URL か、この端末のフォルダを指定します
            </span>
          </div>
          <Languages />
          {/* フォルダは今の作業中のブランチのまま解析する。ブランチを選んで取得するのは、URL から追加するとき */}
          <div className="add-field">
            <label className="add-label" htmlFor={branchId}>
              解析するブランチ
            </label>
            <input id={branchId} name="branch" type="text" disabled aria-describedby={branchNoteId} />
            <span id={branchNoteId} className="add-note">
              GitHub の URL から追加するときに指定します。今は準備中です
            </span>
          </div>
          <div className="add-field">
            <label className="add-label" htmlFor={skipId}>
              解析しないフォルダ
            </label>
            <input
              id={skipId}
              name="skip"
              type="text"
              autoComplete="off"
              spellCheck={false}
              defaultValue="vendor/, testdata/"
              aria-describedby={skipNoteId}
            />
            <span id={skipNoteId} className="add-note">
              カンマで区切ります
            </span>
          </div>
        </div>
        {problem?.kind === "failed" && (
          <p className="add-error add-failed" role="alert">
            {failed}
          </p>
        )}
        <div className="add-actions">
          <a className="add-cancel" href={screenHref("projects")}>
            やめる
          </a>
          <button className="add-submit" type="submit">
            解析する
          </button>
        </div>
      </form>
    </NoProjectFrame>
  );
}
