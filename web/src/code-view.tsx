import { useEffect, useMemo } from "react";
import type { CSSProperties } from "react";

import type { CodeToken } from "./api-types";
import { useWindow } from "./virtual-rows";

// 画面案の行の高さ。高さを決めておき、見えている行と前後の数行だけを描く（NFR-01）
const lineHeight = 22;
const overscan = 8;
// 選んだ関数の上に、前の数行を見せる
const contextLines = 3;
const tabSize = 4;
// 全角の文字は、半角 2 文字の幅で数える
const wideFrom = "\u2E80";
const wideColumns = 2;

export type LineRange = { start: number; end: number };

export type CodeViewProps = {
  // path は、解析したフォルダからの相対パス
  path: string;
  lines: Array<CodeToken[] | null>;
  functions: number;
  types: number;
  // selected は、色を付ける行の範囲。行は 1 から数える
  selected: LineRange | null;
  changed: boolean;
};

// 見えている行だけを描くと横の幅が行ごとに変わるので、最も長い行の幅を先に決めておく
function columnsOf(tokens: CodeToken[] | null) {
  let columns = 0;
  for (const { text } of tokens ?? []) {
    for (const char of text) {
      if (char === "\t") {
        columns += tabSize - (columns % tabSize);
      } else {
        columns += char >= wideFrom ? wideColumns : 1;
      }
    }
  }
  return columns;
}

function widestLine(lines: Array<CodeToken[] | null>) {
  let widest = 0;
  for (const tokens of lines) {
    widest = Math.max(widest, columnsOf(tokens));
  }
  return widest;
}

function Line({ n, tokens, selected }: { n: number; tokens: CodeToken[] | null; selected: boolean }) {
  return (
    <div
      className="code-line"
      data-line={n}
      data-selected={selected || undefined}
      style={{ top: (n - 1) * lineHeight }}
    >
      <span className="code-number" aria-hidden="true">
        {n}
      </span>
      <span className="code-text">
        {(tokens ?? []).map(({ text, kind }, i) =>
          kind === "" ? (
            text
          ) : (
            // 行の中の部分は並び替わらないので、順番で見分ける
            // oxlint-disable-next-line react/no-array-index-key
            <span key={i} className={`code-${kind}`}>
              {text}
            </span>
          ),
        )}
      </span>
    </div>
  );
}

function Head({ path, lines, functions, types }: { path: string; lines: number; functions: number; types: number }) {
  const folders = path.split("/");
  const name = folders.pop();
  return (
    <div className="code-head">
      <h2>
        {folders.length > 0 && <span className="code-folders">{folders.join(" / ")} / </span>}
        <b>{name}</b>
      </h2>
      <span className="code-size">
        {lines.toLocaleString()}行 · 関数 {functions} · 型 {types}
      </span>
    </div>
  );
}

// MAP-11、MAP-12。どの画面でも同じ見え方でコードを出す
export function CodeView({ path, lines, functions, types, selected, changed }: CodeViewProps) {
  const { element, setElement, first, last, onScroll } = useWindow(lines.length, lineHeight, overscan);
  const columns = useMemo(() => widestLine(lines), [lines]);
  const start = selected?.start ?? 0;

  useEffect(() => {
    if (element !== null && start > 0) {
      element.scrollTo({ top: Math.max(0, start - 1 - contextLines) * lineHeight });
    }
  }, [element, start]);

  const sizerStyle: CSSProperties & Record<"--code-digits", string> = {
    height: lines.length * lineHeight,
    width: `max(100%, calc(${columns}ch + var(--code-gutter)))`,
    "--code-digits": `${String(lines.length).length}ch`,
  };
  const shown = [];
  for (let i = first; i < last; i += 1) {
    const n = i + 1;
    const isSelected = selected !== null && n >= selected.start && n <= selected.end;
    shown.push(<Line key={n} n={n} tokens={lines[i] ?? null} selected={isSelected} />);
  }

  return (
    <section className="code-view" aria-label="コード">
      <Head path={path} lines={lines.length} functions={functions} types={types} />
      {changed && (
        <p className="code-changed">
          解析の後に書き換えられています。色を付けた行と関数の数が、今のコードとずれていることがあります。解析し直すと合います。
        </p>
      )}
      {/* 子にフォーカスを受ける要素が無いので、ブラウザがスクロールの欄にフォーカスを渡し、キーでも送れる */}
      <div ref={setElement} className="code-body" onScroll={onScroll}>
        <div className="code-sizer" style={sizerStyle}>
          {shown}
        </div>
      </div>
    </section>
  );
}
