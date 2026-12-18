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
