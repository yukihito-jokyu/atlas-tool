// SCH-01〜SCH-03。画面案 Fin-Search。WAI-ARIA の combobox で、フォーカスは検索欄に残し、選んでいる候補は aria-activedescendant で伝える
import { useId, useState } from "react";
import type { KeyboardEvent } from "react";
import { flushSync } from "react-dom";

import { leavePlace } from "./code-place";
import { SearchIcon } from "./icons";
import { setPaneClosed } from "./panes";
import { graphHref } from "./screens";
import { SearchList } from "./search-list";
import type { Candidate } from "./search-names";
import { useSearchResults } from "./search-results";

const label = "ファイルや関数を探す";
// Safari は、変換を確定した Enter を、変換が終わった後に、この keyCode で届ける
const composingKeyCode = 229;

export function Search({ project }: { project: string }) {
  const id = useId();
  const [query, setQuery] = useState("");
  const [isOpen, setIsOpen] = useState(false);
  const [moved, setMoved] = useState("");
  const text = query.trim();
  const shown = isOpen && text !== "";
  const { groups, code, message, loading, read, retry } = useSearchResults(project, shown ? text : "");
  const all = groups.flatMap(({ candidates }) => candidates);
  // 番号で覚えると、候補が増えるか減るかしたときに、別の候補に変わる
  const active = Math.max(
    0,
    all.findIndex(({ id: candidate }) => candidate === moved),
  );
  const listed = shown && all.length > 0;

  function change(next: string) {
    setQuery(next);
    setMoved("");
    setIsOpen(true);
    retry();
  }

  // 選んだ所を残すと、開き直した後、その行が届いたときに、選んでいる候補が変わる
  function close() {
    setIsOpen(false);
    setMoved("");
  }

  // 残すと、移った先と関係のない文字が残る
  function finish({ isCode, params }: Candidate) {
    if (isCode) {
      // 閉じた欄は送れないので、行を見せる前に開く
      flushSync(() => setPaneClosed("code", false));
    }
    leavePlace(graphHref(params), params.file ?? "", Number(params.line));
    setQuery("");
    close();
  }

  function move(step: number) {
    if (!shown) {
      setIsOpen(true);
    } else if (all.length > 0) {
      setMoved(all[(active + step + all.length) % all.length]?.id ?? "");
    }
  }

  function openActive() {
    const candidate = all[active];
    if (shown && candidate !== undefined) {
      finish(candidate);
      globalThis.location.hash = graphHref(candidate.params).slice(1);
    }
  }

  function onKeyDown(event: KeyboardEvent) {
    const { isComposing, keyCode } = event.nativeEvent;
    const actions: Record<string, () => void> = {
      ArrowDown: () => move(1),
      ArrowUp: () => move(-1),
      Enter: openActive,
      Escape: () => (shown ? close() : setQuery("")),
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
          onBlur={close}
          onClick={() => setIsOpen(true)}
          onChange={(event) => change(event.target.value)}
          onKeyDown={onKeyDown}
        />
      </label>
      {listed && <SearchList id={id} groups={groups} code={code} active={active} onOpen={finish} />}
      {/* 中身の変化を読み上げるよう、いつも置いておく。候補があるときは、件数を読み上げだけで伝える */}
      <output className={listed ? "search-count" : "search-message"} data-loading={loading || undefined}>
        {message}
      </output>
    </div>
  );
}
