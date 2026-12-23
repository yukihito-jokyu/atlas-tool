import { useCallback, useMemo } from "react";
import type { ReactNode } from "react";

import { fetchCode } from "./api";
import type { CodeProblemName } from "./api";
import type { CodeResponse } from "./api-types";
import { CodeView } from "./code-view";
import { useLoaded } from "./loaded";
import type { Loaded } from "./loaded";
import { withDeclaredNames } from "./declared-names";
import { FunctionCounts } from "./function-counts";
import { usePaneClosed } from "./panes";
import { useScreenParam } from "./screens";
import { StateView } from "./state-view";
import type { Retry } from "./state-view";

const problems: Record<CodeProblemName, { title: string; description: string }> = {
  missing: {
    title: "プロジェクトが見つかりません",
    description: "一覧から外したか、名前が違います。プロジェクトの一覧から開いてください。",
  },
  notAnalyzed: {
    title: "使える解析の結果がありません",
    description: "保存した結果を読めませんでした。ヘッダーの「解析する」で解析し直してください。",
  },
  notInAnalysis: {
    title: "このファイルは解析の結果にありません",
    description: "名前が違うか、解析しないフォルダにあります。ディレクトリの単位の木から開いてください。",
  },
  unreadable: {
    title: "ファイルを読めませんでした",
    description:
      "解析の後に消えたか、リポジトリの外を指すリンクです。理由は atlas を起動した端末の記録にあります。解析し直すと、今のファイルで見られます。",
  },
  tooLarge: {
    title: "ファイルが大きすぎて出せません",
    description: "4MB より大きいファイルは出しません。エディターで開いてください。",
  },
};

// 図を出せない理由。コードの欄が出ていれば、同じ結果を読むコードの欄が出すので、重ねて出さない
export function MapProblem({ problem }: { problem: CodeProblemName }) {
  const codeClosed = usePaneClosed("code");
  const [file] = useScreenParam("file", "", () => true);
  return codeClosed || file === "" ? <StateView kind="empty" {...problems[problem]} /> : null;
}

// 「つながり」のほかの画面で、コードの下に出すもの
export type CodeLook = { hint: string; foot: ReactNode };

function graphLook(inFunctions: boolean): CodeLook {
  return inFunctions
    ? {
        hint: "下線の名前を押すと、右の図で関数を選びます。型はファイルの単位で開きます。",
        foot: <FunctionCounts />,
      }
    : { hint: "下線の名前を押すと、右の図で定義先のファイルを選びます。", foot: null };
}

// function の関数の行に色を付ける。function が無ければ line の行を見せる
function LoadedCode({ code, file, look }: { code: CodeResponse; file: string; look?: CodeLook }) {
  const [unit] = useScreenParam("unit", "", () => true);
  const [fn] = useScreenParam("function", "", () => true);
  const [line] = useScreenParam("line", "", () => true);
  const inFunctions = unit === "function";
  const { lines, definitions } = useMemo(
    () => (inFunctions ? withDeclaredNames(code, file) : code),
    [inFunctions, code, file],
  );
  const functions = code.functions ?? [];
  const selected = functions.find(
    ({ fullName, startLine }) => fullName === fn && (line === "" || String(startLine) === line),
  );
  return (
    <CodeView
      path={file}
      lines={lines ?? []}
      functions={functions.length}
      types={code.types}
      selected={selected === undefined ? null : { start: selected.startLine, end: selected.endLine }}
      line={fn === "" && /^[1-9]\d*$/u.test(line) ? Number(line) : 0}
      changed={code.changed}
      definitions={definitions ?? []}
      // 関数の図に出せない、型と interface のメソッドは、ファイルの単位で見せる
      paramsOf={({ file: defined, function: definedFunction, line: definedLine }) => ({
        ...(inFunctions && definedFunction === "" ? { unit: "file" } : {}),
        file: defined,
        function: definedFunction,
        line: String(definedLine),
      })}
      {...(look ?? graphLook(inFunctions))}
    />
  );
}

type CodeStateProps = Retry & {
  state: Loaded<CodeResponse | CodeProblemName>;
  file: string;
  show: (code: CodeResponse, file: string) => ReactNode;
};

// 読んだコードを show で出す。読む間と読めないときは、その旨を出す
export function CodeState({ state, file, show, onRetry, focusRetry }: CodeStateProps) {
  if (state.kind === "loading") {
    return (
      <StateView kind="loading" label="コードを読み込んでいます">
        <span className="code-skeleton" />
      </StateView>
    );
  }
  if (state.kind === "error") {
    return (
      <StateView
        kind="error"
        title="コードを読み込めませんでした"
        description="atlas が動いているかを確かめて、もう一度読み込んでください。"
        onRetry={onRetry}
        focusRetry={focusRetry}
      />
    );
  }
  if (typeof state.value === "string") {
    return <StateView kind="empty" {...problems[state.value]} />;
  }
  return show(state.value, file);
}

// file のコードを読み、読めたら show で出す
export function CodeOf({
  file,
  show,
  ...retry
}: Retry & { file: string; show: (code: CodeResponse, file: string) => ReactNode }) {
  const [project] = useScreenParam("project", "", () => true);
  const load = useCallback(async () => await fetchCode(project, file), [project, file]);
  return <CodeState {...retry} state={useLoaded(load)} file={file} show={show} />;
}

// URL の file のコードを出す
export function FileCode({ look, ...retry }: Retry & { look?: CodeLook }) {
  const [file] = useScreenParam("file", "", () => true);
  const show = useCallback(
    (code: CodeResponse, shown: string) => <LoadedCode code={code} file={shown} look={look} />,
    [look],
  );
  return <CodeOf {...retry} file={file} show={show} />;
}
