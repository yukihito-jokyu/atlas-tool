import { useLayoutEffect } from "react";

import { CheckIcon, ChevronIcon } from "./icons";
import { useMenuButton } from "./menu-button";

export type Choice = { value: string; label: string; hint?: string };

type Props = {
  name: string;
  choices: readonly Choice[];
  value: string;
  onChoose: (value: string) => void;
  // 画面案 Fin-Hotspot の「フォルダ: すべて」のように、ボタンに名前も出す
  showName?: boolean;
};

// ボタンに今の値を出し、押すと選べる値を並べるメニュー。画面案 Fin-DepthMenu、Fin-PeriodMenu
export function ChoiceMenu({ name, choices, value, onChoose, showName = false }: Props) {
  const menu = useMenuButton(value);
  const { isOpen } = menu;
  const menuRef = menu.menuProps.ref;

  // 開いた直後に測り、画面からはみ出す側と反対の、ボタンの端に揃える。右に揃えたメニューはボタンが行の左へ折り返すと左へ、
  // 左に揃えたメニューはボタンが行の右にあると右へはみ出す
  useLayoutEffect(() => {
    const element = menuRef.current;
    if (!isOpen || element === null) {
      return;
    }
    const { left, right } = element.getBoundingClientRect();
    if (left < 0) {
      element.classList.add("choice-menu-start");
    } else if (right > document.documentElement.clientWidth) {
      element.classList.add("choice-menu-end");
    }
  }, [isOpen, menuRef]);
  const label = choices.find((choice) => choice.value === value)?.label;

  return (
    <span className="switch">
      <button type="button" className="project-button" aria-label={`${name} ${label}`} {...menu.buttonProps}>
        {showName ? <span className="choice-menu-label">{`${name}: ${label}`}</span> : label}
        <ChevronIcon />
      </button>
      {menu.isOpen && (
        <div className="project-menu choice-menu" aria-label={name} {...menu.menuProps}>
          {choices.map((item) => (
            <button
              key={item.value}
              type="button"
              role="menuitem"
              className="project-menu-item switch-item"
              aria-current={item.value === value ? "true" : undefined}
              onClick={() => {
                menu.close();
                onChoose(item.value);
              }}
            >
              <span className="switch-name">
                {item.label}
                {item.hint !== undefined && <span className="project-menu-hint">{item.hint}</span>}
              </span>
              {item.value === value && <CheckIcon />}
            </button>
          ))}
        </div>
      )}
    </span>
  );
}
