import { useEffect, useState } from "react";

import { fetchPackages, fetchVersion } from "./api";
import type { PackagesResponse } from "./api-types";
import { FileCode } from "./file-code";
import { FileTree } from "./file-tree";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { Overview } from "./overview";
import { PackageMap } from "./package-map";
import { useScreenParam } from "./screens";
import { Reloadable, StateView } from "./state-view";
import type { Retry } from "./state-view";

// MAP-01。ファイル（#72）と関数（#6）の単位は、まだない。ファイルの単位では、URL の file のコードだけを出す
const units = [
  { value: "directory", label: "ディレクトリ" },
  { value: "file", label: "ファイル" },
  { value: "function", label: "関数" },
];

// 選び直したときは、読み終えるまで前の図を出したままにして、ちらつかせない
function usePackages(project: string, selected: string) {
  const [state, setState] = useState<Loaded<PackagesResponse | "missing" | "notAnalyzed">>({ kind: "loading" });

  useEffect(() => {
    let stopped = false;

    async function load() {
      try {
        const value = await fetchPackages(project, selected);
        if (!stopped) {
          setState({ kind: "done", value });
        }
      } catch {
        if (!stopped) {
          setState({ kind: "error" });
        }
      }
    }
    void load();

    return () => {
      stopped = true;
    };
  }, [project, selected]);

  return state;
}

const testViews = new Set(["show", "hide"]);

function useTestView() {
  return useScreenParam("tests", "show", (param) => testViews.has(param));
}

// DIR-06。画面案のとおり、単位の切り替えの右端に置く
function HideTests() {
  const [tests, setTests] = useTestView();

  return (
    <label className="hide-tests">
      テストを隠す
      <input
        type="checkbox"
        role="switch"
        checked={tests === "hide"}
        aria-checked={tests === "hide"}
        onChange={(event) => setTests(event.target.checked ? "hide" : "show")}
      />
    </label>
  );
}

function Packages({ onRetry, focusRetry }: Retry) {
  const [project] = useScreenParam("project", "", () => true);
  const [selected, select] = useScreenParam("package", "", () => true);
  const [tests] = useTestView();
  const state = usePackages(project, selected);

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="パッケージの図を読み込んでいます">
          <span className="map-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="パッケージの図を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      if (state.value === "missing") {
        return (
          <StateView
            kind="empty"
            title="プロジェクトが見つかりません"
            description="一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。"
          />
        );
      }
      // NAV-04 で振り分けた後に、結果が読めなくなったとき。「解析しています」へ移すと、この起動で解析済みとした様子と食い違い、行き来が止まらない
      if (state.value === "notAnalyzed") {
        return (
          <StateView
            kind="empty"
            title="使える解析の結果がありません"
            description="保存した結果を読めませんでした。ヘッダーの「解析する」で解析し直してください。"
          />
        );
      }
      if ((state.value.packages ?? []).length === 0) {
        return (
          <StateView
            kind="empty"
            title="パッケージが 0 件です"
            description="解析した Go のファイルがありません。解析しないフォルダの指定を確かめてください。"
          />
        );
      }
      return (
        <>
          {state.value.selected === "" && (
            <p className="map-hint">パッケージを押すと、直したときに影響するパッケージに色が付きます。</p>
          )}
          <PackageMap data={state.value} hideTests={tests === "hide"} onSelect={select} />
        </>
      );
    }
  }
}

function Version({ onRetry, focusRetry }: Retry) {
  const state = useLoaded(fetchVersion);

  switch (state.kind) {
    case "loading": {
      return (
        <StateView kind="loading" label="版を読み込んでいます">
          <span className="version-skeleton" />
        </StateView>
      );
    }
    case "error": {
      return (
        <StateView
          kind="error"
          title="版を読み込めませんでした"
          description="atlas が動いているかを確かめて、もう一度読み込んでください。"
          onRetry={onRetry}
          focusRetry={focusRetry}
        />
      );
    }
    case "done": {
      return <p>{state.value.version}</p>;
    }
  }
}

function NameAndVersion() {
  return (
    <>
      <h1>atlas</h1>
      <Reloadable view={Version} />
    </>
  );
}

const depths = [
  { value: "1", label: "1 段だけ" },
  { value: "3", label: "3 段まで" },
  { value: "all", label: "すべて" },
];

// FUN-03 の深さのメニューができるまで、NAV-03 の条件を URL に入れる動きを確かめるための仮の切り替え
function DepthPlaceholder() {
  const [current, setParam] = useScreenParam("depth", "1", (param) => depths.some(({ value }) => value === param));

  return (
    <fieldset>
      <legend>たどる深さ</legend>
      {depths.map(({ value, label }) => (
        <button key={value} type="button" aria-pressed={value === current} onClick={() => setParam(value)}>
          {label}
        </button>
      ))}
    </fieldset>
  );
}

function UnitView({ unit, file }: { unit: string; file: string }) {
  if (unit === "directory") {
    return (
      <>
        <Reloadable view={Packages} />
        <Reloadable view={Overview} />
      </>
    );
  }
  if (unit === "file" && file !== "") {
    return <Reloadable view={FileCode} />;
  }
  return (
    <StateView kind="empty" title="この単位はまだありません" description="今は、ディレクトリの単位だけを使えます。" />
  );
}

function Units() {
  const [unit, setUnit] = useScreenParam("unit", "directory", (param) => units.some(({ value }) => value === param));
  const [file] = useScreenParam("file", "", () => true);

  return (
    <section className="connections" data-unit={unit} aria-labelledby="connections-title">
      {unit === "directory" && (
        <section className="file-tree" aria-label="ファイルの一覧">
          <Reloadable view={FileTree} />
        </section>
      )}
      <div className="connections-head">
        <h1 id="connections-title">つながり</h1>
        <fieldset className="unit-switch">
          <legend>表示の単位</legend>
          {units.map(({ value, label }) => (
            <button key={value} type="button" aria-pressed={value === unit} onClick={() => setUnit(value)}>
              {label}
            </button>
          ))}
        </fieldset>
        {unit === "directory" && <HideTests />}
      </div>
      <div className="connections-view">
        <UnitView unit={unit} file={file} />
      </div>
    </section>
  );
}

// プロジェクトを選ばずに開いたときは、メニューの仮のリンクから来たので、名前と版を出す
export function Connections({ project }: { project: string }) {
  if (project === "") {
    return (
      <>
        <NameAndVersion />
        <DepthPlaceholder />
      </>
    );
  }
  return <Units />;
}
