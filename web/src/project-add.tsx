import { useEffect, useId, useRef, useState } from "react";
import type { FormEvent, InputHTMLAttributes, RefObject } from "react";

import { addProject } from "./api";
import { NoProjectFrame } from "./frame";
import { screenHref } from "./screens";

const reasons: Record<string, string> = {
  empty: "リポジトリの場所が空です。GitHub の URL か、フォルダの場所を入れてください。",
  notFound: "フォルダが見つかりません。/ か ~ から始まる場所を確かめてください。",
  noGoMod: "このフォルダとその下に go.mod が見つかりません。Go のモジュールがあるフォルダを指定してください。",
  registered: "このフォルダは登録済みです。プロジェクトの一覧から開いてください。",
  badUrl:
    "GitHub のリポジトリの URL として読めません。https://github.com/持ち主/名前 か git@github.com:持ち主/名前.git の形で入れてください。",
  credentials:
    "URL に名前かトークンが入っています。atlas はトークンを受け取らないので、外して入れてください。非公開のリポジトリは、端末の git の権限で取得します。",
  repoRegistered: "このリポジトリは登録済みです。プロジェクトの一覧から開いてください。",
  repoNoGoMod: "このリポジトリに go.mod が見つかりません。Go のモジュールがあるリポジトリを指定してください。",
  unreachable:
    "リポジトリが見つからないか、この端末の git に読む権限がありません。URL と、端末で git clone できるかを確かめてください。",
  offline: "GitHub につながりません。ネットワークを確かめて、もう一度押してください。",
  noGit: "git が見つからないので、取得できません。https://git-scm.com/downloads から入れて、もう一度押してください。",
  timeout: "取得が 10 分で終わりませんでした。端末で git clone したフォルダを指定してください。",
  fetchFailed: "取得できませんでした。端末で git clone できるかを確かめて、もう一度押してください。",
};

const branchReasons: Record<string, string> = {
  noBranch: "このブランチがリポジトリにありません。名前を確かめるか、空にして既定のブランチを解析してください。",
};

const failed = "追加できませんでした。atlas が動いているかを確かめて、もう一度押してください。";

// 場所とブランチの理由はその欄の下に、atlas が答えないときは押したボタンの上に出す
type Problem = { kind: "location" | "branch"; text: string } | { kind: "failed" };

// atlas の Add と同じ見分け方。ブランチは URL から取得するときにだけ選べる
function isURL(location: string) {
  const value = location.trim();
  return value.includes("://") || value.startsWith("git@") || value.startsWith("github.com/");
}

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

type AddResult = Awaited<ReturnType<typeof addProject>> | null;

// 登録できたら null を返し、一覧へ移る
function problemOf(result: AddResult): Problem | null {
  if (result?.ok === true) {
    return null;
  }
  const name = result?.problem ?? "";
  const branchText = branchReasons[name];
  if (branchText !== undefined) {
    return { kind: "branch", text: branchText };
  }
  const text = reasons[name];
  return text === undefined ? { kind: "failed" } : { kind: "location", text };
}

type TextFieldProps = {
  label: string;
  name: string;
  note: string;
  error?: string | undefined;
  inputRef?: RefObject<HTMLInputElement | null>;
} & Omit<InputHTMLAttributes<HTMLInputElement>, "id" | "name" | "type">;

function TextField({ label, name, note, error, inputRef, ...input }: TextFieldProps) {
  const id = useId();
  const noteId = useId();
  const errorId = useId();
  return (
    <div className="add-field">
      <label className="add-label" htmlFor={id}>
        {label}
      </label>
      <input
        ref={inputRef}
        id={id}
        name={name}
        type="text"
        autoComplete="off"
        spellCheck={false}
        aria-invalid={error === undefined ? undefined : true}
        aria-describedby={error === undefined ? noteId : `${errorId} ${noteId}`}
        {...input}
      />
      {error !== undefined && (
        <span id={errorId} className="add-error" role="alert">
          {error}
        </span>
      )}
      <span id={noteId} className="add-note">
        {note}
      </span>
    </div>
  );
}

export function ProjectAdd() {
  const [problem, setProblem] = useState<Problem | null>(null);
  const [url, setURL] = useState(false);
  const [fetching, setFetching] = useState(false);
  const sending = useRef(false);
  const leaving = useRef(new AbortController());
  const locationRef = useRef<HTMLInputElement>(null);
  const branchRef = useRef<HTMLInputElement>(null);

  // 「やめる」などで画面を離れたら、送った追加をやめ、atlas に取得を止めさせる
  useEffect(() => {
    const controller = new AbortController();
    leaving.current = controller;
    return () => controller.abort();
  }, []);

  function show(next: Problem) {
    setProblem(next);
    const field = { location: locationRef, branch: branchRef, failed: null }[next.kind];
    field?.current?.focus();
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    // 待つ間にもう一度押されても、2 回送らない。ボタンを無効にすると、押したボタンからフォーカスが落ちる
    if (sending.current) {
      return;
    }
    const form = new FormData(event.currentTarget);
    const location = String(form.get("location")).trim();
    if (location === "") {
      show({ kind: "location", text: reasons.empty ?? "" });
      return;
    }

    sending.current = true;
    setProblem(null);
    setFetching(isURL(location));
    const { signal } = leaving.current;
    const result = await addProject(
      { location, branch: String(form.get("branch") ?? "").trim(), skip: splitFolders(String(form.get("skip"))) },
      signal,
    ).catch(() => null);
    sending.current = false;
    if (signal.aborted) {
      return;
    }
    setFetching(false);

    const next = problemOf(result);
    if (next === null) {
      globalThis.location.hash = screenHref("projects");
      return;
    }
    show(next);
  }

  return (
    <NoProjectFrame settings={false}>
      <form className="add" onSubmit={(event) => void submit(event)} noValidate aria-busy={fetching}>
        <h1>プロジェクトを追加</h1>
        <div className="add-card">
          <TextField
            label="リポジトリの場所"
            name="location"
            note="GitHub の URL か、この端末のフォルダを指定します"
            error={problem?.kind === "location" ? problem.text : undefined}
            inputRef={locationRef}
            onChange={(event) => setURL(isURL(event.currentTarget.value))}
          />
          <Languages />
          {/* フォルダは今の作業中のブランチのまま解析する。ブランチを選んで取得するのは、URL から追加するとき */}
          <TextField
            label="解析するブランチ"
            name="branch"
            note="GitHub の URL から追加するときに入れます。空なら既定のブランチを解析します"
            error={problem?.kind === "branch" ? problem.text : undefined}
            inputRef={branchRef}
            disabled={!url}
          />
          <TextField
            label="解析しないフォルダ"
            name="skip"
            note="カンマで区切ります"
            defaultValue="vendor/, testdata/"
          />
        </div>
        {fetching && (
          <output className="add-note">GitHub から取得しています。大きなリポジトリは数分かかります。</output>
        )}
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
