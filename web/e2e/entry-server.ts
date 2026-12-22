import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { EntryFunction, EntryItem, EntryResponse, EntryStepItem } from "../src/api-types";
import { functionOf } from "./function-server";

export type EntryAsked = { method: string; path: string; file: string; line: string };

const comments = new Map(expected.functions.map((fn) => [fn.fullName, { name: fn.name, comment: fn.comment }]));

function fnOf(fullName: string): EntryFunction {
  const { name, file, line } = functionOf(fullName);
  return { fullName, name, file, line };
}

// API と同じく、コメントの 1 行目から、初めの「名前 は」を除く
function commentOf(fullName: string) {
  const { name = "", comment = "" } = comments.get(fullName) ?? {};
  const [line = ""] = comment.split("\n");
  return line.startsWith(`${name} は`) ? line.slice(name.length + " は".length).trim() : line;
}

// API と同じく、パスの順に並べる
export const sampleEntries: EntryItem[] = expected.entries
  .map(({ method, path, file, line, handler, middleware }) => ({
    method,
    path,
    file,
    line,
    handler: fnOf(handler),
    middleware: middleware.length,
  }))
  .toSorted((x, y) => x.path.localeCompare(y.path));

export function sampleSteps(name: string): EntryStepItem[] {
  const found = expected.entrySteps.find(({ entry }) => entry === name);
  return (found?.steps ?? []).map((step) => ({
    number: step.number,
    depth: step.depth,
    first: 0,
    fn: fnOf(step.function),
    comment: commentOf(step.function),
    callFile: step.file,
    callLine: step.line,
  }));
}

// testdata/sample を解析した答え。入口を選ばなければ、呼ばれる関数のファイルが最も多い POST /orders を選ぶ
export function sampleEntry({ method, path, file, line }: EntryAsked): EntryResponse {
  const selected =
    file === ""
      ? sampleEntries.findIndex((entry) => entry.path === "/orders")
      : sampleEntries.findIndex(
          (entry) =>
            entry.method === method && entry.path === path && entry.file === file && String(entry.line) === line,
        );
  const entry = sampleEntries[selected];
  return {
    entries: sampleEntries,
    selected,
    steps: entry === undefined ? [] : sampleSteps(`${entry.method} ${entry.path}`),
    tests: [],
    unsure: [],
  };
}

// 答えを差し替え、問い合わせた条件を記録する
export async function answerEntry(page: Page, answer: (asked: EntryAsked) => EntryResponse = sampleEntry) {
  const asked: EntryAsked[] = [];
  await page.route("/api/projects/*/entry*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const choice = {
      method: query.get("method") ?? "",
      path: query.get("path") ?? "",
      file: query.get("file") ?? "",
      line: query.get("line") ?? "",
    };
    asked.push(choice);
    await route.fulfill({ json: answer(choice) });
  });
  return asked;
}
