import { useEffect, useState } from "react";

export type Loaded<T> = { kind: "loading" } | { kind: "error" } | { kind: "done"; value: T };

const loading = { kind: "loading" } as const;

// 答えを、どの load の答えかと一緒に持つ。読み直す前の答えは捨てる
function useLoadedBy<T>(load: () => Promise<T>) {
  const [state, setState] = useState<{ by?: () => Promise<T>; loaded: Loaded<T> }>({ loaded: loading });

  useEffect(() => {
    let stopped = false;

    async function run() {
      try {
        const value = await load();
        if (!stopped) {
          setState({ by: load, loaded: { kind: "done", value } });
        }
      } catch {
        if (!stopped) {
          setState({ by: load, loaded: { kind: "error" } });
        }
      }
    }
    void run();

    return () => {
      stopped = true;
    };
  }, [load]);

  return state;
}

// load は、描くたびに作り直さないよう、部品の外で決めた関数を渡す。load が変わると、答えが来るまで読み込み中にする
export function useLoaded<T>(load: () => Promise<T>): Loaded<T> {
  const state = useLoadedBy(load);
  return state.by === load ? state.loaded : loading;
}

// 読み直す間は、前の値を出したままにして、ちらつかせない
export function useKeptLoaded<T>(load: () => Promise<T>): Loaded<T> {
  return useLoadedBy(load).loaded;
}

export type Renewed<T> = { kind: "loading" } | { kind: "error" } | { kind: "done"; value: T; renewing: boolean };

// 読み直す間は、前の値を出したまま、読み直していることを renewing で示す。前に読めていなければ、読み込み中にする
export function useRenewed<T>(load: () => Promise<T>): Renewed<T> {
  const { by, loaded } = useLoadedBy(load);
  if (loaded.kind === "done") {
    return { ...loaded, renewing: by !== load };
  }
  return by === load ? loaded : loading;
}
