// ENT-01。画面案 Fin-EntryMenu。絞り込む欄と、パスごとにまとめた入口
import { useState } from "react";

import type { EntryItem } from "./api-types";
import { nameOfEntry } from "./call-labels";
import { entryHref, groupsOf, matchesEntry, placeAmong } from "./entry-model";
import { CheckIcon, ChevronIcon, SearchIcon } from "./icons";
import { useMenuButton } from "./menu-button";
import { useScreenParam } from "./screens";

const label = "入口を選ぶ";

type ItemsProps = {
  entries: EntryItem[];
  selected: number;
  onItemClick: () => void;
};

function Items({ entries, selected, onItemClick }: ItemsProps) {
  const [project] = useScreenParam("project", "", () => true);
  const [text, setText] = useState("");
  const shown = entries.map((entry, index) => ({ entry, index })).filter(({ entry }) => matchesEntry(entry, text));

  return (
    <div className="entry-choices">
      <label className="entry-filter">
        <SearchIcon />
        <input
          type="search"
          aria-label="入口を絞り込む"
          placeholder="パスの一部で絞る"
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            // 日本語の変換の確定と取り消し、文字の中の移動を、メニューの操作にしない
            if (event.nativeEvent.isComposing || event.key === "Home" || event.key === "End") {
              event.stopPropagation();
            }
          }}
        />
      </label>
      <output className="branch-empty">{shown.length === 0 && "当てはまる入口がありません"}</output>
      <div role="menu" aria-label={label} className="entry-list">
        {groupsOf(shown).map(({ path, items }) => (
          <div key={path}>
            {/* 項目の名前にパスが入っているので、支援技術には読ませない */}
            <div className="entry-group" aria-hidden="true">
              {path}
            </div>
            {items.map(({ entry, index }) => (
              <a
                key={index}
                role="menuitem"
                className="project-menu-item switch-item"
                href={entryHref(project, entry)}
                aria-current={index === selected ? "true" : undefined}
                onClick={onItemClick}
              >
                <span className="switch-name">
                  {nameOfEntry(entry)}
                  <span className="project-menu-hint">
                    {[entry.handler.name || "受け付ける関数はわかりません", placeAmong(entries, entry)]
                      .filter(Boolean)
                      .join(" ")}
                  </span>
                </span>
                {index === selected && <CheckIcon />}
              </a>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}

export function EntryMenu({ entries, selected }: { entries: EntryItem[]; selected: number }) {
  const menu = useMenuButton();
  const current = entries[selected];
  const name = current === undefined ? label : nameOfEntry(current);

  return (
    <span className="switch">
      <button type="button" className="project-button entry-button" aria-label={`入口 ${name}`} {...menu.buttonProps}>
        <b>{name}</b>
        <ChevronIcon />
      </button>
      {menu.isOpen && (
        // 絞り込む欄は role=menu の中に置けないので、role=menu は Items の中に置く
        <div {...menu.menuProps} role={undefined} className="project-menu switch-menu entry-menu">
          {/* 選んだ後も、読み込む間もボタンを残すので、フォーカスをボタンへ戻す */}
          <Items entries={entries} selected={selected} onItemClick={menu.close} />
        </div>
      )}
    </span>
  );
}
