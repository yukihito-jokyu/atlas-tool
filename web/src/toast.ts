import { useSyncExternalStore } from "react";

// NAV-05
const shownMs = 3000;

// id は、同じ文を続けて出したときも、読み上げ直させるために変える
let shown: { id: number; text: string } | null = null;
let lastId = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => listeners.delete(onChange);
}

function change(next: typeof shown) {
  shown = next;
  for (const onChange of listeners) {
    onChange();
  }
}

export function hideToast() {
  clearTimeout(timer);
  change(null);
}

export function showToast(text: string) {
  clearTimeout(timer);
  timer = setTimeout(hideToast, shownMs);
  lastId += 1;
  change({ id: lastId, text });
}

export function useToast() {
  return useSyncExternalStore(subscribe, () => shown);
}
