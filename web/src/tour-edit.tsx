// 画面案 Fin-TourEdit。読む順番を並べ替え、ファイルを外す（TUR-05）。「保存する」まで、atlas には送らない
import { useEffect, useRef, useState } from "react";
import type { KeyboardEvent, PointerEvent, RefObject } from "react";

import type { TourItem, TourOrderRequest, TourResponse } from "./api-types";

// 変えた順番を保存し、並べた順番を返す（TUR-06）
async function saveTourOrder(project: string, request: TourOrderRequest): Promise<TourResponse> {
  const path = `/api/projects/${encodeURIComponent(project)}/tour/order`;
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
  return response.json();
}

type Control = "handle" | "up" | "down" | "remove";

const halves = 2;

function moved(files: TourItem[], from: number, to: number) {
  const next = [...files];
  const [file] = next.splice(from, 1);
  if (file !== undefined) {
    next.splice(to, 0, file);
  }
  return next;
}

// 動かしたり外したりした後も、キーボードで続けられるよう、フォーカスを同じ行か隣の行のボタンに置き直す。
// 保存の答えを待つ間（locked）は、遅れて届いた答えで変えた順番を上書きしないよう、何も変えない
function useDraft(files: TourItem[], locked: boolean) {
  const [draft, setDraft] = useState(files);
  const [said, setSaid] = useState("");
  const [focus, setFocus] = useState<{ path: string; control: Control } | null>(null);
  const list = useRef<HTMLOListElement>(null);

  useEffect(() => {
    if (focus !== null) {
      const row = list.current?.querySelector(`[data-path="${CSS.escape(focus.path)}"]`);
      row?.querySelector<HTMLElement>(`[data-control="${focus.control}"]`)?.focus();
    }
  }, [focus]);

  const move = (path: string, to: number, control: Control) => {
    const from = draft.findIndex((file) => file.path === path);
    if (locked || from < 0 || to < 0 || to >= draft.length || to === from) {
      return;
    }
    setDraft(moved(draft, from, to));
    setSaid(`${path} を ${to + 1} 番目に移しました`);
    setFocus({ path, control });
  };
  // 読むファイルがなくならないよう、最後の 1 つは外さない
  const remove = (path: string) => {
    const at = draft.findIndex((file) => file.path === path);
    if (locked || at < 0 || draft.length === 1) {
      return;
    }
    const next = draft.filter((file) => file.path !== path);
    setDraft(next);
    setSaid(`${path} を外しました`);
    const neighbor = next[Math.min(at, next.length - 1)];
    if (neighbor !== undefined) {
      setFocus({ path: neighbor.path, control: "remove" });
    }
  };
  const reset = (original: TourItem[]) => {
    if (locked) {
      return;
    }
    setDraft(original);
    setSaid("初めの順番に戻しました");
  };
  return { draft, said, setSaid, list, move, remove, reset };
}

// つまみは、押したまま動かすと、指の高さにある行の位置へ移す。上下の矢印キーでも 1 つずつ動かす。
// 行を動かすと DOM の中で置き直されてポインターの捕捉が外れるので、動きはページ全体で受ける
function useHandle(
  move: (path: string, to: number, control: Control) => void,
  list: RefObject<HTMLOListElement | null>,
) {
  const latest = useRef(move);
  useEffect(() => {
    latest.current = move;
  });
  const targetAt = (path: string, y: number) => {
    const rows = [...(list.current?.querySelectorAll<HTMLElement>("[data-path]") ?? [])];
    return rows.filter(
      (row) => row.dataset.path !== path && row.getBoundingClientRect().top + row.offsetHeight / halves < y,
    ).length;
  };
  const drag = (path: string) => {
    const ended = new AbortController();
    const stop = () => ended.abort();
    // 窓の外でボタンを離すと pointerup が届かないので、ボタンを押していない動きが来たら終える
    const follow = (event: globalThis.PointerEvent) => {
      if (event.buttons === 0) {
        stop();
        return;
      }
      latest.current(path, targetAt(path, event.clientY), "handle");
    };
    globalThis.addEventListener("pointermove", follow, { signal: ended.signal });
    globalThis.addEventListener("pointerup", stop, { signal: ended.signal });
    globalThis.addEventListener("pointercancel", stop, { signal: ended.signal });
  };
  return (path: string, at: number) => ({
    onPointerDown: (event: PointerEvent<HTMLButtonElement>) => {
      if (event.button !== 0) {
        return;
      }
      event.preventDefault();
      drag(path);
    },
    onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) => {
      const step = { ArrowUp: -1, ArrowDown: 1 }[event.key];
      if (step !== undefined) {
        event.preventDefault();
        move(path, at + step, "handle");
      }
    },
  });
}

function HandleIcon() {
  return (
    <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
      <circle cx="9" cy="6" r="1.5" />
      <circle cx="15" cy="6" r="1.5" />
      <circle cx="9" cy="12" r="1.5" />
      <circle cx="15" cy="12" r="1.5" />
      <circle cx="9" cy="18" r="1.5" />
      <circle cx="15" cy="18" r="1.5" />
    </svg>
  );
}

type Props = {
  project: string;
  tour: TourResponse;
  onDone: (saved: TourResponse | null) => void;
};

export function TourEdit({ project, tour, onDone }: Props) {
  const [saving, setSaving] = useState(false);
  const { draft, said, setSaid, list, move, remove, reset } = useDraft(tour.files ?? [], saving);
  const handle = useHandle(move, list);
  const [failed, setFailed] = useState(false);
  const head = useRef<HTMLHeadingElement>(null);

  useEffect(() => head.current?.focus(), []);

  const save = async () => {
    if (saving) {
      return;
    }
    // 前の失敗の知らせを消してから知らせ直す。消さないと、同じ文のままで、支援技術に届かない
    setFailed(false);
    setSaving(true);
    setSaid("順番を保存しています");
    // 外したファイルは、欄を開いたときに解析から作った順番にあって、残さなかったものだけにする。
    // 欄を開いた後にほかのタブで解析し直して増えたファイルは、この欄に出ていないので外さない
    const files = draft.map((file) => file.path);
    const removed = (tour.original ?? []).map((file) => file.path).filter((path) => !files.includes(path));
    try {
      onDone(await saveTourOrder(project, { files, removed }));
    } catch {
      setFailed(true);
      setSaving(false);
      setSaid("");
    }
  };

  const cancel = () => {
    if (!saving) {
      onDone(null);
    }
  };

  return (
    <section className="tour-card tour-edit" aria-labelledby="tour-edit-title">
      <div className="tour-card-head">
        <h2 id="tour-edit-title" ref={head} tabIndex={-1}>
          順番を変える
        </h2>
        <span id="tour-edit-hint" className="tour-count">
          つまみを動かすか、矢印のボタンで並べ替えます
        </span>
      </div>
      {failed && (
        <p className="tour-read-failed" role="alert">
          順番を保存できませんでした。atlas が動いているかを確かめて、もう一度保存してください。
        </p>
      )}
      <ol className="tour-edit-files" ref={list}>
        {draft.map(({ path }, i) => (
          <li key={path} data-path={path}>
            <button
              type="button"
              className="tour-edit-handle"
              data-control="handle"
              aria-label={`${path} を動かす`}
              aria-describedby="tour-edit-hint"
              aria-disabled={saving}
              {...handle(path, i)}
            >
              <HandleIcon />
            </button>
            <span className="tour-edit-file">
              {i + 1}. {path}
            </span>
            <button
              type="button"
              data-control="up"
              aria-label={`${path} を上へ`}
              aria-disabled={saving || i === 0}
              onClick={() => move(path, i - 1, "up")}
            >
              ↑
            </button>
            <button
              type="button"
              data-control="down"
              aria-label={`${path} を下へ`}
              aria-disabled={saving || i === draft.length - 1}
              onClick={() => move(path, i + 1, "down")}
            >
              ↓
            </button>
            <button
              type="button"
              data-control="remove"
              aria-label={`${path} を外す`}
              aria-disabled={saving || draft.length === 1}
              onClick={() => remove(path)}
            >
              ×
            </button>
          </li>
        ))}
      </ol>
      <p className="visually-hidden" aria-live="polite">
        {said}
      </p>
      <div className="tour-edit-actions">
        <button
          type="button"
          className="tour-edit-reset"
          aria-disabled={saving}
          onClick={() => reset(tour.original ?? [])}
        >
          初めの順番に戻す
        </button>
        <button type="button" aria-disabled={saving} onClick={cancel}>
          やめる
        </button>
        <button type="button" className="tour-edit-save" aria-disabled={saving} onClick={() => void save()}>
          保存する
        </button>
      </div>
    </section>
  );
}
