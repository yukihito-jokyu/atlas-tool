// TUR-04、TUR-06。読む順番で読んだファイル。atlas の保存先（6.2）に、プロジェクトごとに残す
import { useCallback, useEffect, useSyncExternalStore } from "react";

import type { ReadFileRequest, ReadFilesResponse } from "./api-types";

function readFilesPath(project: string) {
  return `/api/projects/${encodeURIComponent(project)}/tour/read`;
}

// 読んだファイルを、読んだ順に返す
async function fetchReadFiles(project: string): Promise<string[]> {
  const path = readFilesPath(project);
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  const body: ReadFilesResponse = await response.json();
  return body.files ?? [];
}

// 足すだけなので、送り直しても同じ記録になる
async function saveReadFile(project: string, request: ReadFileRequest): Promise<void> {
  const path = readFilesPath(project);
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
}

// failed は、保存できずに、保存してある記録に戻したこと
export type ReadFiles =
  { kind: "loading" } | { kind: "unreadable" } | { kind: "read"; files: ReadonlySet<string>; failed: boolean };

// プロジェクトごとに 1 本ある、読むと送るの列。確認した印（changes-marks.ts）と同じく、読むのも列に並べ、
// 読んだ記録に、送ってまだ答えのないファイルを重ねて見せる。読み直した答えが、それより前に送った分を落とさないためである
class ReadLine {
  readonly #project: string;
  #last: Promise<void> = Promise.resolve();
  #read: ReadFiles = { kind: "loading" };
  readonly #waiting: string[] = [];
  #failed = false;
  // 最後に開いた番号と、読み直し終えた番号。違う間は、前に読んだ印がほかのタブで外して足し直した前のものかもしれないので、
  // 出さず、移っても比べない。前の読み直しの完了では解かない
  #opened = 0;
  #reread = 0;
  // 一覧から外した後。列に残った分を、足し直したプロジェクトに送らない
  #forgotten = false;
  #shown: ReadFiles = { kind: "loading" };
  readonly #listeners = new Set<() => void>();

  constructor(project: string) {
    this.#project = project;
  }

  readonly subscribe = (onChange: () => void) => {
    this.#listeners.add(onChange);
    return () => this.#listeners.delete(onChange);
  };

  readonly shown = () => this.#shown;

  // 開くたびに読み直し、ほかのタブで読んだファイルと、ほかのタブで外して足し直したことも入れる
  open() {
    this.#failed = false;
    this.#opened += 1;
    this.#publish();
    this.#reload(this.#opened);
  }

  forget() {
    this.#forgotten = true;
  }

  #reload(opened?: number) {
    this.#enqueue(async () => {
      try {
        this.#read = { kind: "read", files: new Set(await fetchReadFiles(this.#project)), failed: false };
      } catch {
        this.#read = { kind: "unreadable" };
      }
      if (opened !== undefined) {
        this.#reread = opened;
      }
      this.#publish();
    });
  }

  add(path: string) {
    if (this.#shown.kind === "read" && this.#shown.files.has(path)) {
      return;
    }
    this.#waiting.push(path);
    this.#publish();
    this.#enqueue(async () => {
      // 読めなかった後は送らない。送ると、読めなかったと出している画面と、保存先が食い違う
      if (!this.#forgotten && this.#read.kind === "read" && !this.#read.files.has(path)) {
        try {
          await saveReadFile(this.#project, { file: path });
          this.#read = { ...this.#read, files: new Set(this.#read.files).add(path) };
          this.#failed = false;
        } catch {
          // 付いたように見えて残らないことのないよう、保存してある記録を読み直して戻す
          this.#failed = true;
          this.#reload();
        }
      }
      this.#waiting.splice(this.#waiting.indexOf(path), 1);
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
    if (this.#reread !== this.#opened) {
      this.#shown = { kind: "loading" };
    } else if (this.#read.kind === "read") {
      this.#shown = { kind: "read", files: new Set([...this.#read.files, ...this.#waiting]), failed: this.#failed };
    } else {
      this.#shown = this.#read;
    }
    for (const onChange of this.#listeners) {
      onChange();
    }
  }
}

const lines = new Map<string, ReadLine>();

function lineOf(project: string) {
  const found = lines.get(project);
  if (found !== undefined) {
    return found;
  }
  const line = new ReadLine(project);
  lines.set(project, line);
  return line;
}

export function useReadFiles(project: string) {
  const line = lineOf(project);
  const read = useSyncExternalStore(line.subscribe, line.shown);

  useEffect(() => {
    line.open();
  }, [line]);

  const add = useCallback((path: string) => line.add(path), [line]);
  return { read, add };
}

// 外した後に同じ名前のフォルダを足すと、同じ ID を使い直すので、読み直すまで前の印を出さないよう、列ごと捨てる
export function forgetReadFiles(project: string) {
  lines.get(project)?.forget();
  lines.delete(project);
}
