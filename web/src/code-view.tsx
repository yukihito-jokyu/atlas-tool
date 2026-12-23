import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties, ReactNode, RefObject } from "react";

import type { CodeDefinition, CodeToken, CodeUse } from "./api-types";
import { onLeavePlace, rememberedPlace, rememberPlace } from "./code-place";
import { rulerOf } from "./code-ruler";
import { screenParamsHref, setScreenParams } from "./screens";
import { usePlacement, useWindow } from "./virtual-rows";

// 画面案の行の高さ。高さを決めておき、見えている行と前後の数行だけを描く（NFR-01）
const lineHeight = 22;
const overscan = 8;
// 選んだ関数の上に、前の数行を見せる
const contextLines = 3;
export type LineRange = { start: number; end: number };
const noUses: CodeUse[] = [];

export type CodeViewProps = {
  // path は、解析したフォルダからの相対パス
  path: string;
  lines: Array<CodeToken[] | null>;
  functions: number;
  types: number;
  // selected は、色を付ける行の範囲。行は 1 から数える
  selected: LineRange | null;
  // line は、selected が無いときに見せて、印を付ける行。0 なら送らない
  line: number;
  changed: boolean;
  // definitions は、字句の definition の番号が指す定義
  definitions: CodeDefinition[];
  // paramsOf は、下線の名前を押したときに変える、URL の条件
  paramsOf: (definition: CodeDefinition) => Record<string, string>;
  hint: string;
  // foot は、コードの下に出すもの
  foot?: ReactNode;
  // uses は、行の右に添える、名前を使っているファイルの数と、使われていない関数の印（HOT-08）
  uses?: CodeUse[];
};

type LineProps = {
  n: number;
  tokens: CodeToken[] | null;
  selected: boolean;
  pointed: boolean;
  paramsOf: (definition: number) => Record<string, string> | null;
  onFollow: (definition: number) => void;
  uses: CodeUse[];
};

// MAP-11。下線の名前は、図で定義先を選ぶリンクにする。新しいタブで開けるよう、href も持たせる
function Ref({ text, params, onFollow }: { text: string; params: Record<string, string>; onFollow: () => void }) {
  return (
    <a
      className="code-ref"
      href={screenParamsHref(params)}
      onClick={(event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
          return;
        }
        // href は描いたときの URL から作るので、押したときの URL の条件を残すよう、ここで変える
        event.preventDefault();
        onFollow();
        setScreenParams(params);
      }}
    >
      {text}
    </a>
  );
}

// 1 行に名前が 2 つ以上あるときは、どの名前の印かを書く
function UseMark({ use, named }: { use: CodeUse; named: boolean }) {
  const text = use.unused ? "使われていません" : `${use.users}ファイルが使用`;
  return (
    <span className="code-use" data-unused={use.unused || undefined}>
      {named ? (
        <>
          {`${use.name} `}
          <span className="code-use-count">{text}</span>
        </>
      ) : (
        text
      )}
    </span>
  );
}

// 並べた印が、行番号の右に収まるかを返す。印の幅は、並べて描いた初めに 1 度だけ測り、欄の幅が変わるたびに比べ直す
function useFits(marks: RefObject<HTMLSpanElement | null>) {
  const [fits, setFits] = useState(true);
  useLayoutEffect(() => {
    const element = marks.current;
    const body = element?.closest(".code-body");
    if (!element || !(body instanceof HTMLElement)) {
      return;
    }
    const width = element.getBoundingClientRect().width;
    const number = element.closest(".code-line")?.querySelector(".code-number")?.getBoundingClientRect().width ?? 0;
    const check = () => setFits(width <= body.clientWidth - number);
    check();
    const observer = new ResizeObserver(check);
    observer.observe(body);
    return () => observer.disconnect();
  }, [marks]);
  return fits;
}

// 1 行に印が 2 つ以上あり、欄に収まらないときは、1 つにまとめ、押すと名前ごとの印を折り返して出す
function UseMarks({ uses }: { uses: CodeUse[] }) {
  const [open, setOpen] = useState(false);
  const list = useId();
  const marksRef = useRef<HTMLSpanElement>(null);
  const listRef = useRef<HTMLSpanElement>(null);
  const fits = useFits(marksRef);
  // 下の端の行で開いても、開いた印を欄の中に送って見せる
  useEffect(() => {
    if (open && !fits) {
      listRef.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [open, fits]);
  return (
    <span ref={marksRef} className="code-uses" data-collapsed={!fits || undefined} data-open={open || undefined}>
      {!fits && (
        <button
          type="button"
          className="code-uses-toggle"
          aria-expanded={open}
          aria-controls={list}
          onClick={() => setOpen(!open)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              setOpen(false);
            }
          }}
        >
          {`${uses.length}つの名前`}
        </button>
      )}
      <span id={list} ref={listRef} className="code-uses-list">
        {uses.map((use) => (
          <UseMark key={use.name} use={use} named />
        ))}
      </span>
    </span>
  );
}

function UseMarksOf({ uses }: { uses: CodeUse[] }) {
  const [only, ...rest] = uses;
  if (only !== undefined && rest.length === 0) {
    return (
      <span className="code-uses">
        <UseMark use={only} named={false} />
      </span>
    );
  }
  // 別のファイルで同じ行に別の印が付いたら、まとめるかを測り直す
  return <UseMarks key={uses.map((use) => `${use.name} ${use.users} ${use.unused}`).join(",")} uses={uses} />;
}

function usesAt(found: Map<number, CodeUse[]>, n: number) {
  return found.get(n) ?? noUses;
}

function usesByLine(uses: CodeUse[] = []) {
  const found = new Map<number, CodeUse[]>();
  for (const use of uses) {
    found.set(use.line, [...usesAt(found, use.line), use]);
  }
  return found;
}

function Line({ n, tokens, selected, pointed, paramsOf, onFollow, uses }: LineProps) {
  return (
    <div
      className="code-line"
      data-line={n}
      data-selected={selected || undefined}
      data-used={uses.length > 0 || undefined}
      aria-current={pointed ? "location" : undefined}
      style={{ top: (n - 1) * lineHeight }}
    >
      <span className="code-number" aria-hidden="true">
        {n}
      </span>
      <span className="code-text">
        {(tokens ?? []).map(({ text, kind, definition }, i) => {
          const params = definition === undefined ? null : paramsOf(definition);
          if (definition !== undefined && params !== null) {
            // 行の中の部分は並び替わらないので、順番で見分ける
            // oxlint-disable-next-line react/no-array-index-key
            return <Ref key={i} text={text} params={params} onFollow={() => onFollow(definition)} />;
          }
          return kind === "" ? (
            text
          ) : (
            // oxlint-disable-next-line react/no-array-index-key
            <span key={i} className={`code-${kind}`}>
              {text}
            </span>
          );
        })}
      </span>
      {uses.length > 0 && <UseMarksOf uses={uses} />}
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
export function CodeView({
  path,
  lines,
  functions,
  types,
  selected,
  line,
  changed,
  definitions,
  paramsOf,
  hint,
  foot,
  uses,
}: CodeViewProps) {
  const { element, setElement, first, last, onScroll, visible } = useWindow(lines.length, lineHeight, overscan);
  const ruler = useMemo(() => rulerOf(lines.map((tokens) => (tokens ?? []).map(({ text }) => text).join(""))), [lines]);
  const hasRefs = definitions.length > 0;
  const usesOf = useMemo(() => usesByLine(uses), [uses]);
  function lineParams(definition: number) {
    const found = definitions[definition];
    return found === undefined ? null : paramsOf(found);
  }
  const start = selected?.start ?? line;
  const isFunction = selected !== null;
  // 関数と、その始まる行の 1 行だけとを選び替えたときも、見せ直す
  const target = useMemo(() => ({ start, isFunction }), [start, isFunction]);

  const showStart = useCallback(() => {
    if (element !== null && target.start > 0) {
      element.scrollTo({ top: Math.max(0, target.start - 1 - contextLines) * lineHeight });
    }
  }, [element, target]);

  const showPlace = useCallback(() => {
    const place = rememberedPlace();
    if (element !== null && place !== null) {
      element.scrollTo({ top: place });
    } else {
      showStart();
    }
  }, [element, showStart]);
  const isPlaced = usePlacement(element, visible, showPlace);

  // 今見せている行を選び直すと、URL が変わっても start は変わらず、上の effect が動かない
  const leave = useCallback(
    (href: string, file: string, to: number) => {
      // 閉じて隠した欄の送りは読めない
      const shown = element !== null && element.clientHeight > 0 ? element : null;
      // 開いた直後で、まだ行へ送っていない欄の送りは、読んでいた所ではない
      if (shown !== null && isPlaced()) {
        rememberPlace(shown.scrollTop);
      }
      if (file === path && to === start) {
        showStart();
        // 履歴が増えないときに前の所を覚えたままにすると、後で「戻る」を押したとき、この行を見せない
        if (shown !== null && href === globalThis.location.hash) {
          rememberPlace(shown.scrollTop);
        }
      }
    },
    [element, path, start, showStart, isPlaced],
  );
  useEffect(() => onLeavePlace(leave), [leave]);

  function follow(definition: number) {
    const found = definitions[definition];
    if (found !== undefined) {
      leave(screenParamsHref(paramsOf(found)), found.file, found.line);
    }
  }

  const sizerStyle: CSSProperties & Record<"--code-digits", string> = {
    height: lines.length * lineHeight,
    "--code-digits": `${String(lines.length).length}ch`,
  };
  const shown = [];
  for (let i = first; i < last; i += 1) {
    const n = i + 1;
    const isSelected = selected !== null && n >= selected.start && n <= selected.end;
    shown.push(
      <Line
        key={n}
        n={n}
        tokens={lines[i] ?? null}
        selected={isSelected}
        pointed={selected === null && n === line}
        paramsOf={lineParams}
        onFollow={follow}
        uses={usesAt(usesOf, n)}
      />,
    );
  }

  return (
    <section className="code-view" aria-label="コード">
      <Head path={path} lines={lines.length} functions={functions} types={types} />
      {changed && (
        <p className="code-changed">
          解析の後に書き換えられています。色を付けた行と関数の数が、今のコードとずれていることがあります。解析し直すと合います。
        </p>
      )}
      {/* 描いた行に下線の名前のリンクがあると、ブラウザはスクロールの欄を Tab の順に入れないので、入れる */}
      {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex */}
      <div ref={setElement} className="code-body" tabIndex={0} onScroll={onScroll}>
        <div className="code-sizer" style={sizerStyle}>
          <div className="code-ruler" aria-hidden="true">
            {ruler}
          </div>
          {shown}
        </div>
      </div>
      {hasRefs && <p className="code-hint">{hint}</p>}
      {foot}
    </section>
  );
}
