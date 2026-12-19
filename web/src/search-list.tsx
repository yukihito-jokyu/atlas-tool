// 検索の候補の一覧。画面案 Fin-Search
import { useEffect, useRef } from "react";
import type { MouseEvent } from "react";

import { Badge } from "./call-badge";
import { graphHref } from "./screens";
import type { CodeSearch } from "./search-code";
import type { Candidate, Group } from "./search-names";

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

function Groups({
  groups,
  id,
  active,
  onOpen,
}: {
  groups: Group[];
  id: string;
  active: number;
  onOpen: (candidate: Candidate) => void;
}) {
  const all = groups.flatMap(({ candidates }) => candidates);
  return groups.map(({ label: kind, count, candidates }) => (
    <fieldset key={kind} className="search-group" aria-labelledby={`${id}-${kind}`}>
      <div id={`${id}-${kind}`} className="search-kind">
        {kind} {count.toLocaleString()}
      </div>
      {candidates.map((candidate) => {
        const at = all.indexOf(candidate);
        return (
          <Option
            key={candidate.id}
            candidate={candidate}
            id={`${id}-${at}`}
            active={at === active}
            onOpen={() => onOpen(candidate)}
          />
        );
      })}
      {count > candidates.length && (
        <div className="search-rest">ほか {(count - candidates.length).toLocaleString()} 件。文字を足すと絞れます</div>
      )}
    </fieldset>
  ));
}

type SearchListProps = {
  id: string;
  groups: Group[];
  code: CodeSearch;
  // active は、すべての候補を通した番号
  active: number;
  onOpen: (candidate: Candidate) => void;
};

export function SearchList({ id, groups, code, active, onOpen }: SearchListProps) {
  return (
    // 押した時点でフォーカスが検索欄を離れると、候補が閉じて、押したことにならない
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions
    <div className="search-popup" onMouseDown={(event: MouseEvent) => event.preventDefault()}>
      {/* select と datalist は、種類の見出しと場所を出せない */}
      {/* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role */}
      <div id={id} role="listbox" aria-label="検索の候補">
        <Groups groups={groups} id={id} active={active} onOpen={onOpen} />
      </div>
      {(code.searching || code.note !== "") && (
        <p className="search-note" data-loading={code.searching || undefined}>
          {code.searching ? "コードの中を探しています。" : code.note}
        </p>
      )}
      <p className="search-hint">↑↓ で選び、Enter で開きます</p>
    </div>
  );
}
