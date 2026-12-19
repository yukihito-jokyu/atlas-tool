import { useEffect, useState } from "react";

export type Loaded<T> = { kind: "loading" } | { kind: "error" } | { kind: "done"; value: T };

// load は、描くたびに作り直さないよう、部品の外で決めた関数を渡す
export function useLoaded<T>(load: () => Promise<T>): Loaded<T> {
  const [state, setState] = useState<Loaded<T>>({ kind: "loading" });

  useEffect(() => {
    async function run() {
      try {
        setState({ kind: "done", value: await load() });
      } catch {
        setState({ kind: "error" });
      }
    }
    void run();
  }, [load]);

  return state;
}

// 読み直す間は、前の値を出したままにして、ちらつかせない。読み直す前の答えは捨てる
export function useKeptLoaded<T>(load: () => Promise<T>): Loaded<T> {
  const [state, setState] = useState<Loaded<T>>({ kind: "loading" });

  useEffect(() => {
    let stopped = false;

    async function run() {
      try {
        const value = await load();
        if (!stopped) {
          setState({ kind: "done", value });
        }
      } catch {
        if (!stopped) {
          setState({ kind: "error" });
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
