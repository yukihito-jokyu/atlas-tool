// DIF-10。確認した印。一覧と図で同じものを使うので、切り替えても読み直さない
import { useEffect, useRef, useState } from "react";

import { fetchMarks, saveMark } from "./api";
import type { MarkScope } from "./api";
import { useScreenParam } from "./screens";

// failed は、保存できずに、保存してある印に戻したこと
export type Marks =
  { kind: "loading" } | { kind: "unreadable" } | { kind: "read"; marked: ReadonlySet<string>; failed: boolean };

async function readMarks(project: string, scope: MarkScope, failed: boolean): Promise<Marks> {
  try {
    return { kind: "read", marked: new Set(await fetchMarks(project, scope)), failed };
  } catch {
    return { kind: "unreadable" };
  }
}

function withMark(marks: Marks, fullName: string, checked: boolean): Marks {
  if (marks.kind !== "read") {
    return marks;
  }
  const marked = new Set(marks.marked);
  if (checked) {
    marked.add(fullName);
  } else {
    marked.delete(fullName);
  }
  return { kind: "read", marked, failed: false };
}

export function useMarks({ branch, worktree }: MarkScope) {
  const [project] = useScreenParam("project", "", () => true);
  const key = JSON.stringify([project, branch, worktree]);
  const [held, setHeld] = useState<{ key: string; marks: Marks }>();
  // 続けて押した分を、押した順に送る。並べて送ると、付けて外したものが、付いたまま残ることがある
  const sending = useRef<Promise<void>>(Promise.resolve());

  useEffect(() => {
    let stopped = false;
    async function read() {
      const marks = await readMarks(project, { branch, worktree }, false);
      if (!stopped) {
        setHeld({ key, marks });
      }
    }
    void read();
    return () => {
      stopped = true;
    };
  }, [key, project, branch, worktree]);

  function mark(fullName: string, checked: boolean) {
    const scope = { branch, worktree };
    setHeld((last) => (last?.key === key ? { key, marks: withMark(last.marks, fullName, checked) } : last));
    const before = sending.current;
    async function send() {
      await before;
      try {
        await saveMark(project, scope, { function: fullName, checked });
      } catch {
        // 付いたように見えて残らないことのないよう、保存してある印に戻す
        const marks = await readMarks(project, scope, true);
        setHeld((last) => (last?.key === key ? { key, marks } : last));
      }
    }
    sending.current = send();
  }

  return { marks: held?.key === key ? held.marks : ({ kind: "loading" } as const), mark };
}
