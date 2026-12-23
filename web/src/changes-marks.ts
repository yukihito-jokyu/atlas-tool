// DIF-10。確認した印。一覧と図で同じものを使うので、切り替えても読み直さない
import { useEffect, useSyncExternalStore } from "react";

import { fetchMarks, saveMark } from "./api";
import type { MarkScope } from "./api";
import { useScreenParam } from "./screens";

// marked は、確認した関数の fullName ごとの、確認したときの指紋。failed は、保存できずに、保存してある印に戻したこと
export type Marks =
  { kind: "loading" } | { kind: "unreadable" } | { kind: "read"; marked: ReadonlyMap<string, string>; failed: boolean };

type Change = { fullName: string; digest: string; checked: boolean };

function withChange(marked: ReadonlyMap<string, string>, { fullName, digest, checked }: Change) {
  const next = new Map(marked);
  if (checked) {
    next.set(fullName, digest);
  } else {
    next.delete(fullName);
  }
  return next;
}

// プロジェクトと印をまとめる単位ごとに 1 本ある、読むと送るの列。画面を作り直しても引き継ぐ。
// 並べて送ると、付けて外したものが、付いたまま残ることがある。読むのも列に並べるので、読んだ印は、それより前に押した分を含む
class MarksLine {
  readonly #project: string;
  readonly #scope: MarkScope;
  #last: Promise<void> = Promise.resolve();
  #read: Marks = { kind: "loading" };
  // 押したが、まだ答えのない分。読んだ印に重ねて見せる
  readonly #waiting: Change[] = [];
  #failed = false;
  #shown: Marks = { kind: "loading" };
  readonly #listeners = new Set<() => void>();

  constructor(project: string, scope: MarkScope) {
    this.#project = project;
    this.#scope = scope;
  }

  readonly subscribe = (onChange: () => void) => {
    this.#listeners.add(onChange);
    return () => this.#listeners.delete(onChange);
  };

  readonly shown = () => this.#shown;

  // 開き直したら、前に保存できなかったことは出さない
  open() {
    this.#failed = false;
    this.#publish();
    this.read();
  }

  read() {
    this.#enqueue(async () => {
      try {
        this.#read = { kind: "read", marked: await fetchMarks(this.#project, this.#scope), failed: false };
      } catch {
        this.#read = { kind: "unreadable" };
      }
      this.#publish();
    });
  }

  mark(change: Change) {
    this.#waiting.push(change);
    this.#publish();
    this.#enqueue(async () => {
      // 読めなかった後は送らない。送ると、読めなかったと出している画面と、保存先が食い違う
      if (this.#read.kind === "read") {
        try {
          await saveMark(this.#project, this.#scope, {
            function: change.fullName,
            checked: change.checked,
            digest: change.digest,
          });
          this.#read = { ...this.#read, marked: withChange(this.#read.marked, change) };
          // 次に保存できたら、知らせを消す。答えを待つ間は残す
          this.#failed = false;
        } catch {
          // 付いたように見えて残らないことのないよう、後に押した分を送ってから読み直し、保存してある印に戻す
          this.#failed = true;
          this.read();
        }
      }
      this.#waiting.splice(this.#waiting.indexOf(change), 1);
      this.#publish();
    });
  }

  #enqueue(step: () => Promise<void>) {
    const before = this.#last;
    this.#last = (async () => {
      await before;
      await step();
    })();
  }

  #publish() {
    if (this.#read.kind === "read") {
      let marked = this.#read.marked;
      for (const change of this.#waiting) {
        marked = withChange(marked, change);
      }
      this.#shown = { kind: "read", marked, failed: this.#failed };
    } else {
      this.#shown = this.#read;
    }
    for (const onChange of this.#listeners) {
      onChange();
    }
  }
}

const lines = new Map<string, MarksLine>();

function lineOf(project: string, scope: MarkScope) {
  const key = JSON.stringify([project, scope.branch, scope.worktree]);
  const found = lines.get(key);
  if (found !== undefined) {
    return found;
  }
  const line = new MarksLine(project, scope);
  lines.set(key, line);
  return line;
}

export function useMarks({ branch, worktree }: MarkScope) {
  const [project] = useScreenParam("project", "", () => true);
  const line = lineOf(project, { branch, worktree });
  const marks = useSyncExternalStore(line.subscribe, line.shown);

  // 開くたびに読み直し、ほかのタブで付けた印も入れる
  useEffect(() => {
    line.open();
  }, [line]);

  function mark(fullName: string, digest: string, checked: boolean) {
    line.mark({ fullName, digest, checked });
  }

  return { marks, mark };
}
