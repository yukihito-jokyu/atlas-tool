import { useEffect, useId, useRef, useState } from "react";
import type { FocusEvent, KeyboardEvent, MouseEvent } from "react";

// メニューの項目と、その上の絞り込む欄
function itemsOf(menu: HTMLElement | null) {
  return [...(menu?.querySelectorAll<HTMLElement>("[role=menuitem], input") ?? [])];
}

// WAI-ARIA のメニューボタン。項目は矢印のほかに Tab でもたどれ、フォーカスがメニューの外へ出たら、ボタンへ戻るときも閉じる。
// value を渡すと、URL が変わっても閉じず、value が変わったときだけ閉じる。画面が URL を置き換えるだけで、選んでいる途中のメニューが閉じないように
export function useMenuButton(value?: string) {
  const [open, setOpen] = useState<"closed" | "first" | "last">("closed");
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (open !== "closed") {
      const items = itemsOf(menuRef.current);
      // 項目を読み込んでいる間は、メニューに置く。ボタンに残すと、外へ出ても閉じない
      ((open === "first" ? items.at(0) : items.at(-1)) ?? menuRef.current)?.focus();
    }
  }, [open]);

  function close() {
    setOpen("closed");
    buttonRef.current?.focus();
  }

  // 履歴を戻ると、開いたまま中の項目が描き直されて、フォーカスが失われる
  useEffect(() => {
    if (open === "closed" || value !== undefined) {
      return;
    }
    const onHash = () => {
      setOpen("closed");
      buttonRef.current?.focus();
    };
    globalThis.addEventListener("hashchange", onHash);
    return () => globalThis.removeEventListener("hashchange", onHash);
  }, [open, value]);

  const openedWith = useRef(value);
  useEffect(() => {
    if (open === "closed") {
      openedWith.current = value;
    } else if (value !== openedWith.current) {
      setOpen("closed");
      buttonRef.current?.focus();
    }
  }, [open, value]);

  function onButtonKey(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(event.key === "ArrowDown" ? "first" : "last");
    }
  }

  function onMenuKey(event: KeyboardEvent) {
    const all = itemsOf(menuRef.current);
    const at = all.indexOf(document.activeElement as HTMLElement);
    const moves: Record<string, number> = {
      ArrowDown: at + 1,
      ArrowUp: at - 1,
      Home: 0,
      End: all.length - 1,
    };
    const next = moves[event.key];
    if (event.key === "Escape") {
      event.preventDefault();
      close();
    } else if (next !== undefined && all.length > 0) {
      event.preventDefault();
      all.at((next + all.length) % all.length)?.focus();
    }
  }

  // 今の URL と同じリンクは移動も hashchange も起こさないので、ボタンへ戻さないとフォーカスを失う
  function onItemClick(event: MouseEvent<HTMLAnchorElement>) {
    if (event.defaultPrevented || event.currentTarget.href === globalThis.location.href) {
      close();
    } else {
      setOpen("closed");
    }
  }

  return {
    isOpen: open !== "closed",
    dismiss: () => setOpen("closed"),
    close,
    onItemClick,
    buttonProps: {
      ref: buttonRef,
      "aria-haspopup": "menu" as const,
      "aria-expanded": open !== "closed",
      "aria-controls": open === "closed" ? undefined : menuId,
      // 押した時点でフォーカスがボタンへ移ると、メニューが閉じてから押したことになり、開き直してしまう
      onMouseDown: (event: MouseEvent) => {
        if (open !== "closed") {
          event.preventDefault();
        }
      },
      onClick: () => (open === "closed" ? setOpen("first") : close()),
      onKeyDown: onButtonKey,
    },
    menuProps: {
      ref: menuRef,
      id: menuId,
      role: "menu",
      tabIndex: -1,
      onKeyDown: onMenuKey,
      onBlur: (event: FocusEvent) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setOpen("closed");
        }
      },
    },
  };
}
