import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import type { RefObject } from "react";

import type { CodeUse } from "./api-types";

// open が true なら line の印の一覧を開き、false なら閉じる
export type UsesOpen = (line: number, open: boolean) => void;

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

type UseMarksProps = { uses: CodeUse[]; line: number; open: boolean; onOpen: UsesOpen };

// 1 行に印が 2 つ以上あり、欄に収まらないときは、1 つにまとめ、押すと名前ごとの印を折り返して出す。
// 開いた一覧は下の行に重なるので、印の外を押すか Esc で閉じ、まとめなくなったときも閉じる
function UseMarks({ uses, line, open, onOpen }: UseMarksProps) {
  const list = useId();
  const marksRef = useRef<HTMLSpanElement>(null);
  const listRef = useRef<HTMLSpanElement>(null);
  const fits = useFits(marksRef);
  useEffect(() => {
    if (open && fits) {
      onOpen(line, false);
    }
  }, [open, fits, line, onOpen]);
  useEffect(() => {
    if (!open) {
      return;
    }
    // 下の端の行で開いても、開いた印を欄の中に送って見せる
    listRef.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
    const onPointer = (event: PointerEvent) => {
      if (!(event.target instanceof Node && marksRef.current?.contains(event.target))) {
        onOpen(line, false);
      }
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onOpen(line, false);
      }
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, line, onOpen]);
  return (
    <span ref={marksRef} className="code-uses" data-collapsed={!fits || undefined} data-open={open || undefined}>
      {!fits && (
        <button
          type="button"
          className="code-uses-toggle"
          aria-expanded={open}
          aria-controls={list}
          onClick={() => onOpen(line, !open)}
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

export function UseMarksOf({ uses, line, open, onOpen }: UseMarksProps) {
  const [only, ...rest] = uses;
  if (only !== undefined && rest.length === 0) {
    return (
      <span className="code-uses">
        <UseMark use={only} named={false} />
      </span>
    );
  }
  // 別のファイルで同じ行に別の印が付いたら、まとめるかを測り直す
  return (
    <UseMarks
      key={uses.map((use) => `${use.name} ${use.users} ${use.unused}`).join(",")}
      uses={uses}
      line={line}
      open={open}
      onOpen={onOpen}
    />
  );
}
