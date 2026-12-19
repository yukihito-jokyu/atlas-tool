// SCH-01〜SCH-03。画面案 Fin-Search。WAI-ARIA の combobox で、フォーカスは検索欄に残し、選んでいる候補は aria-activedescendant で伝える
import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import type { KeyboardEvent, MouseEvent } from "react";

import { fetchNames } from "./api";
import { Badge } from "./call-badge";
import { SearchIcon } from "./icons";
import { useKeptLoaded } from "./loaded";
import { graphHref } from "./screens";
import { kindsOf, search } from "./search-names";
import type { Candidate, Group, Kinds } from "./search-names";

const label = "ファイルや関数を探す";
// Safari は、変換を確定した Enter を、変換が終わった後に、この keyCode で届ける
const composingKeyCode = 229;

const problems = {
  noProject: "プロジェクトを選ぶと、その中のファイルと関数を探せます。",
  loading: "探す名前を読み込んでいます。",
  notAnalyzed: "このプロジェクトには、使える解析の結果がありません。解析が終わると探せます。",
  error: "探す名前を読み込めませんでした。atlas が動いているかを確かめて、文字を入れ直してください。",
};

// 名前は、検索欄に入るたびに 1 度だけ読み、打つたびには読まない。解析し直した後に戻ると、新しい名前になる
function useKinds(project: string): { kinds: Kinds | keyof typeof problems; read: () => void } {
  const [reads, setReads] = useState(0);
  const load = useCallback(async () => {
    if (reads === 0 || project === "") {
      return null;
    }
    const names = await fetchNames(project);
    return { project, kinds: names === null ? ("notAnalyzed" as const) : kindsOf(names) };
  }, [reads, project]);
  const state = useKeptLoaded(load);
  const read = useCallback(() => setReads((count) => count + 1), []);

  if (project === "") {
    return { kinds: "noProject", read };
  }
  if (state.kind === "error") {
    return { kinds: "error", read };
  }
  // 前のプロジェクトの名前は、読み直す間も使わない
  return { kinds: state.kind === "done" && state.value?.project === project ? state.value.kinds : "loading", read };
}

function Option({
  candidate,
  id,
  active,
  onOpen,
}: {
  candidate: Candidate;
  id: string;
  active: boolean;
  onOpen: () => void;
}) {
  const ref = useRef<HTMLAnchorElement>(null);

  useEffect(() => {
    if (active) {
      ref.current?.scrollIntoView({ block: "nearest" });
    }
  }, [active]);

  return (
    <a
      ref={ref}
      id={id}
      // option の要素は、リンクにできない
      // oxlint-disable-next-line jsx-a11y/prefer-tag-over-role
      role="option"
      tabIndex={-1}
      aria-selected={active}
      className="search-option"
      href={graphHref(candidate.params)}
      onClick={(event) => {
        // 修飾キー付きは新しいタブで開くので、候補を閉じない
        if (!(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)) {
          onOpen();
        }
      }}
    >
      <span className="search-name">
        <b>{candidate.name}</b>
        {candidate.test && <Badge kind="test" text="テスト" />}
      </span>
      <span className="search-place">{candidate.place}</span>
    </a>
  );
}

function Groups({ groups, id, active, onOpen }: { groups: Group[]; id: string; active: number; onOpen: () => void }) {
  const all = groups.flatMap(({ candidates }) => candidates);
  return groups.map(({ label: kind, count, candidates }) => (
    <fieldset key={kind} className="search-group" aria-labelledby={`${id}-${kind}`}>
      <div id={`${id}-${kind}`} className="search-kind">
        {kind} {count.toLocaleString()}
      </div>
      {candidates.map((candidate) => {
        const at = all.indexOf(candidate);
        return (
          <Option key={candidate.id} candidate={candidate} id={`${id}-${at}`} active={at === active} onOpen={onOpen} />
        );
      })}
      {count > candidates.length && (
        <div className="search-rest">ほか {(count - candidates.length).toLocaleString()} 件。文字を足すと絞れます</div>
      )}
    </fieldset>
  ));
}

function messageOf(kinds: Kinds | keyof typeof problems, groups: Group[], query: string) {
  if (typeof kinds === "string") {
    return problems[kinds];
  }
  return groups.length === 0
    ? `「${query.trim()}」を名前に含む関数とファイルはありません。解析した Go のコードの、関数とファイルの名前から探しました。文字を減らすか、つづりを確かめてください。`
    : groups.map((group) => `${group.label} ${group.count.toLocaleString()} 件`).join("、");
}

export function Search({ project }: { project: string }) {
  const id = useId();
  const [query, setQuery] = useState("");
  const [isOpen, setIsOpen] = useState(false);
  const [moved, setMoved] = useState(0);
  const [shownProject, setShownProject] = useState(project);
  if (shownProject !== project) {
    setShownProject(project);
    setQuery("");
    setIsOpen(false);
  }
  const { kinds, read } = useKinds(project);
  const groups = useMemo(() => (typeof kinds === "string" ? [] : search(kinds, query)), [kinds, query]);
  const all = groups.flatMap(({ candidates }) => candidates);
  // 開いている間に名前を読み直して、候補が減ることがある
  const active = Math.min(moved, all.length - 1);
  const shown = isOpen && query.trim() !== "";
  const listed = shown && all.length > 0;

  function change(next: string) {
    setQuery(next);
    setMoved(0);
    setIsOpen(true);
    if (kinds === "error" || kinds === "notAnalyzed") {
      read();
    }
  }

  // 残すと、移った先と関係のない文字が残る
  function finish() {
    setQuery("");
    setIsOpen(false);
  }

  function move(step: number) {
    if (!shown) {
      setIsOpen(true);
    } else if (all.length > 0) {
      setMoved((active + step + all.length) % all.length);
    }
  }

  function openActive() {
    const candidate = all[active];
    if (shown && candidate !== undefined) {
      globalThis.location.hash = graphHref(candidate.params).slice(1);
      finish();
    }
  }

  function onKeyDown(event: KeyboardEvent) {
    const { isComposing, keyCode } = event.nativeEvent;
    const actions: Record<string, () => void> = {
      ArrowDown: () => move(1),
      ArrowUp: () => move(-1),
      Enter: openActive,
      Escape: () => (shown ? setIsOpen(false) : setQuery("")),
    };
    const action = actions[event.key];
    if (action !== undefined && !isComposing && keyCode !== composingKeyCode) {
      event.preventDefault();
      action();
    }
  }

  return (
    <div className="search">
      <label className="search-field">
        <SearchIcon />
        <input
          type="text"
          role="combobox"
          aria-label={label}
          aria-autocomplete="list"
          aria-expanded={listed}
          aria-controls={listed ? id : undefined}
          aria-activedescendant={listed ? `${id}-${active}` : undefined}
          placeholder={label}
          autoComplete="off"
          spellCheck={false}
          value={query}
          onFocus={read}
          onBlur={() => setIsOpen(false)}
          onClick={() => setIsOpen(true)}
          onChange={(event) => change(event.target.value)}
          onKeyDown={onKeyDown}
        />
      </label>
      {listed && (
        // 押した時点でフォーカスが検索欄を離れると、候補が閉じて、押したことにならない
        // oxlint-disable-next-line jsx-a11y/no-static-element-interactions
        <div className="search-popup" onMouseDown={(event: MouseEvent) => event.preventDefault()}>
          {/* select と datalist は、種類の見出しと場所を出せない */}
          {/* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role */}
          <div id={id} role="listbox" aria-label="検索の候補">
            <Groups groups={groups} id={id} active={active} onOpen={finish} />
          </div>
          <p className="search-hint">↑↓ で選び、Enter で開きます</p>
        </div>
      )}
      {/* 中身の変化を読み上げるよう、いつも置いておく。候補があるときは、件数を読み上げだけで伝える */}
      <output className={listed ? "search-count" : "search-message"} data-loading={kinds === "loading" || undefined}>
        {shown && messageOf(kinds, groups, query)}
      </output>
    </div>
  );
}
